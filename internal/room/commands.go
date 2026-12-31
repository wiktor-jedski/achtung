package room

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/wiktor-jedski/achtung/internal/rules"
	"github.com/wiktor-jedski/achtung/internal/wire"
	"google.golang.org/protobuf/proto"
)

func (r *Room) player(id uint32) *wire.Player {
	for _, p := range r.state.Players {
		if p.Id == id {
			return p
		}
	}
	return nil
}

func (r *Room) ownsPlayers(id uint32) bool {
	for _, p := range r.state.Players {
		if p.Device == id {
			return true
		}
	}
	return false
}

func (r *Room) Command(device uint32, cmd *wire.Command, now time.Time) error {
	r.Poll(now)
	d := r.sessions[device]
	if r.closed != "" {
		return errors.New("Room is closed.")
	}
	if d == nil || !d.Connected {
		return errors.New("Device is not connected.")
	}
	switch cmd.GetAction() {
	case wire.Action_STEER:
		p := r.player(cmd.Player)
		if p == nil || p.Device != device {
			return errors.New("You can only steer your own players.")
		}
		if r.state.Phase == wire.Phase_LOBBY {
			if cmd.Left && cmd.Right && !p.Ready {
				p.Ready = true
				r.revision++
			}
		} else if r.round != nil && !p.Pending && (!r.state.Paused || r.state.ResumeSeconds != 0) {
			c := r.controls[p.Id]
			c.steer(cmd)
			if !p.Alive {
				c.tap = 0 // Carry current holds, not taps, into the next warm-up.
			}
		}
		r.activity()
		return nil
	case wire.Action_ROLE:
		if r.ownsPlayers(device) {
			return errors.New("Remove your players before changing role.")
		}
		if err := r.checkMode(cmd.Mode, device); err != nil {
			return err
		}
		d.Mode = cmd.Mode
	case wire.Action_ADD, wire.Action_EDIT:
		if err := r.setup(d, cmd); err != nil {
			return err
		}
		r.tryNextRound()
	case wire.Action_REMOVE:
		if cmd.Device != 0 {
			if cmd.Player != 0 || device != r.state.Host || cmd.Device == device || r.sessions[cmd.Device] == nil {
				return errors.New("Only the host can remove another device.")
			}
			r.removeDevice(cmd.Device, false)
		} else {
			p := r.player(cmd.Player)
			if p == nil || (p.Device != device && device != r.state.Host) {
				return errors.New("You cannot remove that player.")
			}
			r.removePlayer(p)
		}
		r.settleDeparture()
	case wire.Action_LEAVE:
		r.removeDevice(device, false)
		r.settleDeparture()
	default:
		if device != r.state.Host {
			return errors.New("Only the host can do that.")
		}
		if err := r.manage(cmd); err != nil {
			return err
		}
	}
	r.activity()
	r.revision++
	return nil
}

func (r *Room) manage(cmd *wire.Command) error {
	s := &r.state
	switch cmd.GetAction() {
	case wire.Action_CONFIGURE:
		if s.Phase != wire.Phase_LOBBY {
			return errors.New("Settings are fixed during a match.")
		}
		if err := rules.Validate(cmd.Settings); err != nil {
			return err
		}
		s.Settings = proto.CloneOf(cmd.Settings)
		for _, p := range s.Players {
			p.Ready = false
		}
	case wire.Action_START:
		if s.Phase != wire.Phase_LOBBY || r.connectedPlayers() < 2 {
			return errors.New("Start in the lobby with at least two connected players.")
		}
		for _, p := range s.Players {
			if !p.Ready {
				return errors.New("All players must confirm readiness.")
			}
		}
		r.startRound()
	case wire.Action_RESTART:
		if (r.round == nil && s.Phase != wire.Phase_WAITING) || r.connectedPlayers() < 2 {
			return errors.New("Restart an active round with at least two connected players.")
		}
		r.clearControls(0)
		r.startRound()
	case wire.Action_RESET:
		r.clearRound()
		s.Round, s.Winner = 0, 0
		s.Phase = wire.Phase_LOBBY
		s.Paused, s.ResumeSeconds = false, 0
		r.resumeAt = time.Time{}
		r.clearControls(0)
		for _, p := range s.Players {
			p.Score, p.Ready = 0, false
		}
	case wire.Action_PAUSE:
		if s.Paused || (r.round == nil && s.Phase != wire.Phase_WAITING) {
			return errors.New("Cannot pause now.")
		}
		s.Paused = true
		r.clearControls(0)
	case wire.Action_RESUME:
		if !s.Paused || s.ResumeSeconds != 0 {
			return errors.New("Cannot resume now.")
		}
		r.resumeAt = r.now.Add(3 * time.Second)
		s.ResumeSeconds = secondsLeft(r.resumeAt, r.now)
	case wire.Action_TRANSFER:
		target := r.sessions[cmd.Device]
		if target == nil || !target.Connected || cmd.Device == s.Host {
			return errors.New("Choose another connected device.")
		}
		s.Host = cmd.Device
	case wire.Action_CLOSE:
		r.closed = "Room closed by host."
	default:
		return errors.New("Unsupported action.")
	}
	return nil
}

func validKey(key string) bool {
	if key == "" || len(key) > 32 || key == "Escape" || key == "Unidentified" {
		return false
	}
	for _, c := range key {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func (r *Room) nameTaken(name string, except *wire.Player) bool {
	for _, p := range r.state.Players {
		if p != except && strings.EqualFold(name, p.Name) {
			return true
		}
	}
	return false
}

// Validate the full identity and both bindings before consuming a slot.
func (r *Room) setup(d *session, cmd *wire.Command) error {
	var slot *wire.Player
	if cmd.Action == wire.Action_EDIT {
		slot = r.player(cmd.Player)
		if r.state.Phase != wire.Phase_LOBBY || slot == nil || slot.Device != d.Id {
			return errors.New("Edit your own players in the lobby.")
		}
	} else {
		if cmd.Player != 0 || d.Mode == wire.Mode_SPECTATOR || len(r.state.Players) >= maxPlayers {
			return errors.New("Cannot add a player.")
		}
		if d.Mode != wire.Mode_KEYBOARD && r.ownsPlayers(d.Id) {
			return errors.New("This device already has a player.")
		}
	}
	name := strings.TrimSpace(cmd.Name)
	if name == "" {
		for n := 1; ; n++ {
			name = fmt.Sprintf("Player %d", n)
			if !r.nameTaken(name, slot) {
				break
			}
		}
	} else if !utf8.ValidString(name) || utf8.RuneCountInString(name) > 16 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return errors.New("Use a name with 1 to 16 characters.")
	} else if r.nameTaken(name, slot) {
		return errors.New("That name is already in use.")
	}
	left, right := cmd.LeftKey, cmd.RightKey
	if d.Mode == wire.Mode_KEYBOARD {
		if !validKey(left) || !validKey(right) || left == right {
			return errors.New("Bind two different keys. Escape is reserved for the menu.")
		}
	} else if left != "" || right != "" {
		return errors.New("Only keyboards use key bindings.")
	}
	var taken [maxPlayers + 1]bool
	for _, p := range r.state.Players {
		if p == slot {
			continue
		}
		taken[p.Color] = true
		if d.Mode == wire.Mode_KEYBOARD && p.Device == d.Id && (left == p.LeftKey || left == p.RightKey || right == p.LeftKey || right == p.RightKey) {
			return errors.New("That key is already in use on this keyboard.")
		}
	}
	color := cmd.Color
	if color == 0 {
		for color = 1; taken[color]; color++ {
		}
	}
	if color > maxPlayers || taken[color] {
		return errors.New("Choose an available color.")
	}
	if slot == nil {
		r.nextPlayer++
		slot = &wire.Player{Id: r.nextPlayer, Device: d.Id, Pending: r.round != nil}
		r.controls[slot.Id] = &control{}
		r.state.Players = append(r.state.Players, slot)
	}
	slot.Name, slot.Color, slot.LeftKey, slot.RightKey = name, color, left, right
	slot.Ready = false
	return nil
}
