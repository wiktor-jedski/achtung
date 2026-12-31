package server

import (
	"log/slog"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/wiktor-jedski/achtung/internal/game"
	"github.com/wiktor-jedski/achtung/internal/room"
	"github.com/wiktor-jedski/achtung/internal/wire"
)

type request struct {
	peer     *peer
	cmd      *wire.Command // nil on socket loss
	admitted chan bool
}

type participant struct {
	peer            *peer
	mode            wire.Mode
	steering, lobby window
	strikes         int
	needsFrame      bool
}

type owner struct {
	*Server
	code                string
	slot                int
	requests            chan request
	done                chan struct{}
	room                *room.Room
	devices             map[uint32]*participant
	revision            uint64
	players, spectators int
	phase               wire.Phase
	round               uint32
	ticks               prometheus.Observer
	last                time.Time
	fraction            int64
	odd                 bool
}

func newOwner(s *Server, code string, slot int, seed uint64) *owner {
	now := time.Now()
	return &owner{Server: s, code: code, slot: slot, requests: make(chan request, 64), done: make(chan struct{}), room: room.New(code, seed, now), devices: make(map[uint32]*participant), ticks: s.metrics.ticks.WithLabelValues(strconv.Itoa(slot + 1)), last: now}
}

func (o *owner) run() {
	timer := time.NewTimer(time.Second / game.Hz)
	defer timer.Stop()
	defer o.retire(o)
	defer close(o.done)
	slog.Info("room opened", "slot", o.slot+1)
	defer slog.Info("room closed", "slot", o.slot+1)
	reason := ""
	for reason == "" {
		select {
		case <-o.stop:
			return
		case <-timer.C:
			o.advance(time.Now())
			// Wake at the next actual deadline, not a jittered ticker boundary.
			next := time.Duration((int64(time.Second) - o.fraction + game.Hz - 1) / game.Hz)
			timer.Reset(next - time.Since(o.last))
		case req := <-o.requests:
			now := time.Now()
			wasRunning := o.room.Running()
			o.room.Poll(now)
			if o.room.Closed() == "" {
				o.handle(req, now)
			}
			if !wasRunning || !o.room.Running() {
				o.last, o.fraction = now, 0
			}
			o.publish()
		}
		reason = o.room.Closed()
	}
	for _, d := range o.devices {
		if d.peer != nil {
			d.peer.send(&wire.Event{Closed: reason})
		}
	}
}

func (o *owner) advance(now time.Time) {
	elapsed := now.Sub(o.last)
	o.last = now
	wasRunning := o.room.Running()
	o.room.Poll(now)
	o.publish()
	if !wasRunning || !o.room.Running() {
		o.fraction = 0
		return
	}
	// Keep the remainder in nanoseconds scaled by Hz, not rounded tick lengths.
	o.fraction += elapsed.Nanoseconds() * game.Hz
	steps := o.fraction / int64(time.Second)
	o.fraction %= int64(time.Second)
	if steps > 1 {
		o.metrics.missed.Add(float64(steps - 1))
	}
	if steps > 4 {
		o.metrics.dropped.Add(float64(steps-4) / game.Hz)
		steps = 4
	}
	for ; steps > 0 && o.room.Running(); steps-- {
		start := time.Now()
		o.room.Step()
		o.publish()
		o.odd = !o.odd
		if !o.odd {
			o.broadcastFrame()
		}
		o.ticks.Observe(time.Since(start).Seconds())
	}
}

func (o *owner) handle(req request, now time.Time) {
	p, cmd := req.peer, req.cmd
	if req.admitted != nil {
		welcome, err := o.room.Admit(cmd, now)
		if err != nil {
			p.reject(cmd.Seq, "admission", err.Error())
			req.admitted <- false
			return
		}
		d := o.devices[welcome.Device]
		if d == nil {
			d = &participant{}
			o.devices[welcome.Device] = d
		}
		if d.peer != nil {
			d.peer.send(&wire.Event{Closed: "Session opened on another connection."})
		}
		// The welcome contains the state for this peer. Notify the others once.
		d.peer = nil
		o.publish()
		d.peer, d.needsFrame = p, true
		state := o.room.State()
		for _, device := range state.Devices {
			if device.Id == welcome.Device {
				d.mode = device.Mode
				break
			}
		}
		p.send(&wire.Event{Seq: cmd.Seq, Welcome: welcome, Room: state})
		o.snapshotIfFrozen(d)
		req.admitted <- true
		return
	}
	var id uint32
	var d *participant
	for device, candidate := range o.devices {
		if candidate.peer == p {
			id, d = device, candidate
			break
		}
	}
	// A stale connection cannot act after recovery.
	if d == nil {
		return
	}
	if cmd == nil {
		d.peer = nil
		o.room.Disconnect(id, now)
		return
	}
	limit, usage := o.config.Actions, &d.lobby
	if cmd.Action == wire.Action_STEER {
		limit, usage = o.config.Steering, &d.steering
	}
	if !usage.allow(now, time.Second, limit) {
		p.reject(cmd.Seq, "rate", "Too many commands. Slow down.")
		d.strikes++
		if d.strikes >= 3 {
			p.send(&wire.Event{Closed: "Command limit exceeded."})
			d.peer = nil
			o.room.Disconnect(id, now)
		}
		return
	}
	if cmd.Action == wire.Action_SYNC {
		d.needsFrame = true
		p.send(&wire.Event{Seq: cmd.Seq, Room: o.room.State()})
		o.snapshotIfFrozen(d)
		return
	}
	if err := o.room.Command(id, cmd, now); err != nil {
		p.reject(cmd.Seq, "command", err.Error())
		return
	}
	o.publish()
	if cmd.Action == wire.Action_PAUSE || cmd.Action == wire.Action_RESTART && !o.room.Running() {
		o.broadcastFrame()
	}
	if cmd.Action != wire.Action_STEER && cmd.Action != wire.Action_LEAVE && cmd.Action != wire.Action_CLOSE {
		p.send(&wire.Event{Seq: cmd.Seq})
	}
}

func (o *owner) snapshotIfFrozen(d *participant) {
	if d.peer == nil || d.mode == wire.Mode_CONTROLLER || o.room.Running() {
		return
	}
	if frame := o.room.Frame(true); frame != nil {
		d.peer.send(&wire.Event{Frame: frame})
		d.needsFrame = false
	}
}

func (o *owner) publish() {
	if o.room.Revision() == o.revision || o.room.Closed() != "" {
		return
	}
	o.revision = o.room.Revision()
	state := o.room.State()
	if state.Phase == wire.Phase_WARMUP && (o.phase != state.Phase || o.round != state.Round) {
		o.metrics.rounds.Inc()
		o.odd = false
	}
	o.phase, o.round = state.Phase, state.Round
	viewers := 0
	for _, device := range state.Devices {
		if device.Mode == wire.Mode_SPECTATOR && device.Connected {
			viewers++
		}
	}
	o.metrics.players.Add(float64(len(state.Players) - o.players))
	o.metrics.spectators.Add(float64(viewers - o.spectators))
	o.players, o.spectators = len(state.Players), viewers
	msg := packet{data: encode(&wire.Event{Room: state})}
	for id, d := range o.devices {
		var current *wire.Device
		for _, device := range state.Devices {
			if device.Id == id {
				current = device
				break
			}
		}
		if current == nil {
			if d.peer != nil {
				d.peer.send(&wire.Event{Closed: "You left the room."})
			}
			delete(o.devices, id)
			continue
		}
		if d.peer == nil {
			continue
		}
		if !d.peer.box.push(msg, nil) {
			d.peer.cancel()
			continue
		}
		if d.mode != current.Mode {
			d.mode, d.needsFrame = current.Mode, true
		}
		if d.needsFrame {
			o.snapshotIfFrozen(d)
		}
	}
}

func (o *owner) broadcastFrame() {
	frame := o.room.Frame(false)
	if frame == nil {
		return
	}
	var delta, full []byte
	snapshot := func() []byte {
		if full == nil {
			full = encode(&wire.Event{Frame: o.room.Frame(true)})
		}
		return full
	}
	for _, d := range o.devices {
		if d.peer == nil || d.mode == wire.Mode_CONTROLLER {
			continue
		}
		var data []byte
		if d.needsFrame {
			data, d.needsFrame = snapshot(), false
		} else {
			if delta == nil {
				delta = encode(&wire.Event{Frame: frame})
			}
			data = delta
		}
		if !d.peer.box.push(packet{data: data, arena: true}, snapshot) {
			o.metrics.errors.WithLabelValues("slow").Inc()
			d.peer.cancel()
		}
	}
}
