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

func (r *Room) playerCount(device uint32) int {
	count := 0
	for _, p := range r.state.Players {
		if p.Device == device {
			count++
		}
	}
	return count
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
		if r.round != nil && !p.Pending && (!r.state.Paused || r.state.ResumeSeconds != 0) {
			c := r.controls[p.Id]
			c.steer(cmd)
			if !p.Alive {
				c.tap = 0 // Carry current holds, not taps, into the next warm-up.
			}
		}
		r.activity()
		return nil
	case wire.Action_ADD, wire.Action_ADD_COMPUTER, wire.Action_EDIT:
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
	case wire.Action_START:
		if s.Phase != wire.Phase_LOBBY || !r.canStartRound() {
			return errors.New("Start in the lobby with two players or more, including a connected human.")
		}
		for _, p := range s.Players {
			if p.Device != noDevice && !r.sessions[p.Device].controlsComplete(p) {
				return errors.New("Bind both keys for every keyboard player.")
			}
		}
		r.startRound()
	case wire.Action_RESTART:
		if (r.round == nil && s.Phase != wire.Phase_WAITING) || !r.canStartRound() {
			return errors.New("Restart with two players or more, including a connected human.")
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
			p.Score, p.Pending = 0, false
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
	if len(key) > 32 || key == "Escape" || key == "Unidentified" {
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

// Merge the patch before validating it. Commit only after all checks pass.
func (r *Room) setup(d *session, cmd *wire.Command) error {
	name, color := cmd.Name, cmd.Color
	left, right := cmd.LeftKey, cmd.RightKey
	var slot *wire.Player
	owner := d.Id
	if cmd.Action == wire.Action_EDIT {
		slot = r.player(cmd.Player)
		if slot == nil || (r.state.Phase != wire.Phase_LOBBY && !slot.Pending) {
			return errors.New("Edit players in the lobby or before their first round.")
		}
		owner = slot.Device
		if name == "" {
			name = slot.Name
		}
		if color == 0 {
			color = slot.Color
		}
		if left == "" {
			left = slot.LeftKey
		}
		if right == "" {
			right = slot.RightKey
		}
	} else if cmd.Action == wire.Action_ADD_COMPUTER {
		owner = noDevice
	}
	if owner == noDevice {
		if d.Id != r.state.Host || r.state.Phase != wire.Phase_LOBBY {
			return errors.New("Only the host can set up computer players in the lobby.")
		}
	} else if owner != d.Id {
		return errors.New("You can only edit your own players.")
	}
	if slot == nil {
		if cmd.Player != 0 || len(r.state.Players) >= maxPlayers {
			return errors.New("Cannot add a player.")
		}
		if owner == noDevice {
			if r.playerCount(noDevice) >= maxPlayers-1 {
				return errors.New("Leave one slot for a human player.")
			}
		} else if d.Mode == wire.Mode_TOUCH && r.playerCount(owner) != 0 {
			return errors.New("This device already has a player.")
		}
	}
	if name == "" {
		prefix := "Player"
		if owner == noDevice {
			prefix = "Computer"
		}
		for n := 1; ; n++ {
			name = fmt.Sprintf("%s %d", prefix, n)
			if !r.nameTaken(name, slot) {
				break
			}
		}
	} else {
		name = strings.TrimSpace(name)
		if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 16 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return errors.New("Use a name with 1 to 16 characters.")
		}
		if r.nameTaken(name, slot) {
			return errors.New("That name is already in use.")
		}
	}
	if owner != noDevice && d.Mode == wire.Mode_KEYBOARD {
		if !validKey(left) || !validKey(right) || left != "" && left == right {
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
		if p.Device == owner && (keyUsed(left, p) || keyUsed(right, p)) {
			return errors.New("That key is already in use on this keyboard.")
		}
	}
	if color == 0 {
		for color = 1; taken[color]; color++ {
		}
	}
	if color > maxPlayers || taken[color] {
		return errors.New("Choose an available color.")
	}
	if slot == nil {
		r.nextPlayer++
		slot = &wire.Player{Id: r.nextPlayer, Device: owner, Pending: r.round != nil || r.state.Phase == wire.Phase_WAITING}
		if owner != noDevice {
			r.controls[slot.Id] = &control{}
		}
		r.state.Players = append(r.state.Players, slot)
	}
	slot.Name, slot.Color, slot.LeftKey, slot.RightKey = name, color, left, right
	return nil
}

func keyUsed(key string, p *wire.Player) bool {
	return key != "" && (key == p.LeftKey || key == p.RightKey)
}
