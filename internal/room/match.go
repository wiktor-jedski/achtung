package room

import (
	"github.com/wiktor-jedski/achtung/internal/game"
	"github.com/wiktor-jedski/achtung/internal/wire"
)

const resultDuration = 3 * game.Hz

type control struct {
	held, tap int
	seq       uint32
}

func (c *control) steer(cmd *wire.Command) {
	c.seq = cmd.Seq
	switch {
	case cmd.Left && cmd.Right:
		c.held, c.tap = 0, 0
	case cmd.Left:
		c.held, c.tap = -1, -1
	case cmd.Right:
		c.held, c.tap = 1, 1
	default:
		c.held = 0 // Keep a press that ended between steps.
	}
}

func (r *Room) clearControls(device uint32) {
	for _, p := range r.state.Players {
		if p.Device != noDevice && (device == 0 || p.Device == device) {
			*r.controls[p.Id] = control{}
		}
	}
}

func (r *Room) Running() bool { return r.closed == "" && !r.state.Paused && r.round != nil }

func (r *Room) Frame(full bool) *wire.Frame {
	if r.closed != "" || r.round == nil {
		return nil
	}
	frame := r.round.Frame(full)
	frame.Round = r.state.Round
	if !full && r.replace {
		frame.Replace = true
		r.replace = false
	}
	return frame
}

func (r *Room) clearRound() {
	r.round = nil
	r.state.Seconds = 0
	for i := len(r.state.Players) - 1; i >= 0; i-- {
		p := r.state.Players[i]
		p.Alive = false
		if p.Device != noDevice && r.sessions[p.Device] == nil {
			r.removePlayer(p)
		}
	}
}

func (r *Room) tryNextRound() {
	if r.state.Phase == wire.Phase_WAITING && !r.state.Paused && r.canStartRound() {
		r.startRound()
	}
}

func (r *Room) startRound() {
	r.clearRound()
	s := &r.state
	s.Round++
	s.Phase = wire.Phase_WARMUP
	s.Winner = 0
	s.Seconds = uint32(s.Settings.Values["warmup"])
	r.warmupTicks = s.Seconds * game.Hz
	var entrants [maxPlayers]game.Entrant
	n := 0
	for _, p := range s.Players {
		computer := p.Device == noDevice
		if !computer && !r.sessions[p.Device].controlsComplete(p) {
			continue
		}
		p.Alive, p.Pending = true, false
		entrants[n] = game.Entrant{ID: p.Id, Color: p.Color, Computer: computer}
		n++
	}
	r.round = game.New(s.Settings, r.seed, entrants[:n])
	r.seed++
	r.replace = true
}

// Step consumes held controls or one short tap, then publishes roster changes.
func (r *Room) Step() {
	if !r.Running() {
		return
	}
	s := &r.state
	var inputs [maxPlayers]game.Input
	n := 0
	for _, p := range s.Players {
		if !p.Alive || p.Device == noDevice {
			continue
		}
		c := r.controls[p.Id]
		turn := c.held
		if turn == 0 {
			turn = c.tap
		}
		c.tap = 0
		inputs[n] = game.Input{Player: p.Id, Turn: turn, Seq: c.seq}
		n++
	}
	outcome := r.round.Step(inputs[:n])
	for _, p := range s.Players {
		if p.Alive && !r.round.Alive(p.Id) {
			p.Alive = false
			r.revision++
		}
	}
	// The engine keeps running after settlement. Later deaths do not revoke points.
	if s.Phase == wire.Phase_RESULT {
		r.resultTicks--
		if r.resultTicks == 0 {
			r.finishResult()
			r.revision++
			return
		}
		r.countdown(r.resultTicks)
	} else if outcome.Ended {
		r.settle(outcome.Winner)
	} else if s.Phase == wire.Phase_WARMUP {
		ticks := r.warmupTicks - r.round.Tick()
		r.countdown(ticks)
		if ticks == 0 {
			s.Phase = wire.Phase_LIVE
		}
	}
}

// One departure can remove several live snakes. Count only after all are gone.
func (r *Room) settleDeparture() {
	if r.round == nil || r.state.Phase == wire.Phase_RESULT {
		return
	}
	var survivor uint32
	for _, p := range r.state.Players {
		if p.Alive {
			if survivor != 0 {
				return
			}
			survivor = p.Id
		}
	}
	r.settle(survivor)
}

func (r *Room) settle(winner uint32) {
	r.state.Winner = winner
	if winner != 0 {
		r.player(winner).Score++
	}
	r.state.Phase = wire.Phase_RESULT
	r.resultTicks = resultDuration
	r.countdown(r.resultTicks)
	r.revision++
}

func (r *Room) countdown(ticks uint32) {
	seconds := (ticks + game.Hz - 1) / game.Hz
	if seconds != r.state.Seconds {
		r.state.Seconds = seconds
		r.revision++
	}
}

func (r *Room) wonMatch() bool {
	s := &r.state
	winner := r.player(s.Winner)
	if winner == nil || winner.Score < uint32(s.Settings.Values["target"]) {
		return false
	}
	var second uint32
	for _, p := range s.Players {
		if p != winner {
			second = max(second, p.Score)
		}
	}
	return winner.Score >= second+uint32(s.Settings.Values["lead"])
}

func (r *Room) finishResult() {
	// Start the idle clock on leaving play, not at the last steering event.
	r.activity()
	s := &r.state
	if r.wonMatch() {
		// Retain even expired entrants for the final standings until reset.
		r.round = nil
		s.Seconds = 0
		s.Phase = wire.Phase_FINAL
		for _, p := range s.Players {
			p.Alive, p.Pending = false, false
		}
		return
	}
	if r.canStartRound() {
		r.startRound()
		return
	}
	r.clearRound()
	s.Winner = 0
	s.Phase = wire.Phase_WAITING
}
