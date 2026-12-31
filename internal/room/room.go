// Package room manages one room in the caller's event loop.
package room

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"slices"
	"time"

	"github.com/wiktor-jedski/achtung/internal/game"
	"github.com/wiktor-jedski/achtung/internal/rules"
	"github.com/wiktor-jedski/achtung/internal/wire"
)

const (
	maxPlayers     = 8
	maxSpectators  = 8
	recoveryWindow = 30 * time.Second
	emptyLimit     = 5 * time.Minute
	idleLimit      = 15 * time.Minute
)

type session struct {
	*wire.Device
	token                string
	connectedAt, expires time.Time
}

type Room struct {
	state                    wire.RoomState
	sessions                 map[uint32]*session
	controls                 map[uint32]*control
	nextDevice, nextPlayer   uint32
	revision                 uint64
	closed                   string
	now, idleUntil, resumeAt time.Time
	empty                    bool

	seed                     uint64
	round                    *game.Round
	warmupTicks, resultTicks uint32
	replace                  bool
}

func New(code string, seed uint64, now time.Time) *Room {
	return &Room{
		state:    wire.RoomState{Code: code, Settings: rules.Defaults()},
		sessions: make(map[uint32]*session), controls: make(map[uint32]*control),
		seed: seed, now: now, empty: true, idleUntil: now.Add(emptyLimit),
	}
}

// State is read-only and valid until the next event.
func (r *Room) State() *wire.RoomState { return &r.state }
func (r *Room) Revision() uint64       { return r.revision }
func (r *Room) Closed() string         { return r.closed }

func (r *Room) checkMode(mode wire.Mode) error {
	if mode < wire.Mode_SPECTATOR || mode > wire.Mode_TOUCH {
		return errors.New("Choose a device type.")
	}
	spectators := mode == wire.Mode_SPECTATOR
	count := 0
	for _, d := range r.state.Devices {
		if (d.Mode == wire.Mode_SPECTATOR) == spectators {
			count++
		}
	}
	if spectators && count >= maxSpectators {
		return errors.New("The room already has eight spectators.")
	}
	if !spectators && count >= maxPlayers {
		return errors.New("The room already has eight player devices.")
	}
	return nil
}

// Admit returns the same device ID on recovery so the owner can retire a stale socket.
func (r *Room) Admit(cmd *wire.Command, now time.Time) (*wire.Welcome, error) {
	r.Poll(now)
	if r.closed != "" {
		return nil, errors.New("Room is closed.")
	}
	var d *session
	switch cmd.GetAction() {
	case wire.Action_CREATE, wire.Action_JOIN:
		if cmd.Action == wire.Action_CREATE {
			if r.nextDevice != 0 || cmd.Code != "" {
				return nil, errors.New("Cannot create this room.")
			}
		} else if cmd.Code != r.state.Code || r.nextDevice == 0 {
			return nil, errors.New("Room not found.")
		}
		if err := r.checkMode(cmd.Mode); err != nil {
			return nil, err
		}
		r.nextDevice++
		d = &session{Device: &wire.Device{Id: r.nextDevice, Mode: cmd.Mode, Connected: true}, token: rand.Text(), connectedAt: now}
		r.sessions[d.Id] = d
		r.state.Devices = append(r.state.Devices, d.Device)
	case wire.Action_RECOVER:
		for _, candidate := range r.sessions {
			if subtle.ConstantTimeCompare([]byte(candidate.token), []byte(cmd.Token)) == 1 {
				d = candidate
				break
			}
		}
		if d == nil || (cmd.Code != "" && cmd.Code != r.state.Code) {
			return nil, errors.New("Session is not available.")
		}
		if !d.Connected {
			d.connectedAt = now
		}
		d.Connected = true
		d.expires = time.Time{}
		// Sequence numbers and held input belong to the old socket.
		r.clearControls(d.Id)
	default:
		return nil, errors.New("Invalid admission action.")
	}
	if r.state.Host == 0 {
		r.state.Host = d.Id
	}
	wasEmpty := r.empty
	r.empty = false
	if wasEmpty || cmd.Action != wire.Action_RECOVER {
		r.activity()
	}
	r.tryNextRound()
	r.revision++
	return &wire.Welcome{Device: d.Id, Token: d.token, Rules: rules.Definitions()}, nil
}

func (r *Room) chooseHost() uint32 {
	var best *session
	for _, pub := range r.state.Devices {
		if !pub.Connected {
			continue
		}
		d := r.sessions[pub.Id]
		if best == nil || (best.Mode == wire.Mode_SPECTATOR && d.Mode != wire.Mode_SPECTATOR) ||
			((best.Mode == wire.Mode_SPECTATOR) == (d.Mode == wire.Mode_SPECTATOR) && d.connectedAt.Before(best.connectedAt)) {
			best = d
		}
	}
	if best == nil {
		return 0
	}
	return best.Id
}

// Setup validates each assigned key. A keyboard needs both to play.
func (d *session) controlsComplete(p *wire.Player) bool {
	return d.Mode == wire.Mode_TOUCH || p.LeftKey != "" && p.RightKey != ""
}

func (r *Room) connectedPlayers() int {
	count := 0
	for _, p := range r.state.Players {
		if d := r.sessions[p.Device]; d != nil && d.Connected && d.controlsComplete(p) {
			count++
		}
	}
	return count
}

func (r *Room) removePlayer(p *wire.Player) {
	if p.Alive {
		r.round.Remove(p.Id)
	}
	delete(r.controls, p.Id)
	r.state.Players = slices.DeleteFunc(r.state.Players, func(candidate *wire.Player) bool { return candidate == p })
}

// A lost session cannot return, but its entrants can still win this round.
func (r *Room) removeDevice(id uint32, expired bool) {
	delete(r.sessions, id)
	r.state.Devices = slices.DeleteFunc(r.state.Devices, func(d *wire.Device) bool { return d.Id == id })
	if r.state.Host == id {
		r.state.Host = r.chooseHost()
	}
	keepScore := r.round != nil || r.state.Phase == wire.Phase_FINAL
	for i := len(r.state.Players) - 1; i >= 0; i-- {
		p := r.state.Players[i]
		if p.Device == id && (!expired || !keepScore || p.Pending) {
			r.removePlayer(p)
		}
	}
	r.checkEmpty()
	r.revision++
}

func (r *Room) checkEmpty() {
	if r.empty {
		return
	}
	for _, d := range r.state.Devices {
		if d.Connected {
			return
		}
	}
	r.empty = true
	r.idleUntil = r.now.Add(emptyLimit)
	r.state.IdleSeconds = 0
}

func (r *Room) Disconnect(id uint32, now time.Time) {
	r.Poll(now)
	d := r.sessions[id]
	if r.closed != "" || d == nil || !d.Connected {
		return
	}
	d.Connected = false
	d.expires = now.Add(recoveryWindow)
	r.clearControls(id)
	r.checkEmpty()
	r.revision++
}

func (r *Room) activity() {
	if !r.empty {
		r.idleUntil = r.now.Add(idleLimit)
	}
	if r.state.IdleSeconds != 0 {
		r.state.IdleSeconds = 0
		r.revision++
	}
}

func secondsLeft(deadline, now time.Time) uint32 {
	if !now.Before(deadline) {
		return 0
	}
	return uint32((deadline.Sub(now) + time.Second - 1) / time.Second)
}

// Poll services wall clocks even when no gameplay ticks can run.
func (r *Room) Poll(now time.Time) {
	if r.closed != "" {
		return
	}
	r.now = now
	for id, d := range r.sessions {
		if !d.Connected && !now.Before(d.expires) {
			r.removeDevice(id, true)
		}
	}
	if !r.resumeAt.IsZero() {
		left := secondsLeft(r.resumeAt, now)
		if left != r.state.ResumeSeconds {
			r.state.ResumeSeconds = left
			if left == 0 {
				r.resumeAt = time.Time{}
				r.state.Paused = false
				r.tryNextRound()
			}
			r.revision++
		}
	}
	if !r.empty && r.Running() {
		return
	}
	if !now.Before(r.idleUntil) {
		r.closed = "Room closed after inactivity."
		return
	}
	var warning uint32
	if !r.empty && r.idleUntil.Sub(now) <= time.Minute {
		warning = secondsLeft(r.idleUntil, now)
	}
	if warning != r.state.IdleSeconds {
		r.state.IdleSeconds = warning
		r.revision++
	}
}
