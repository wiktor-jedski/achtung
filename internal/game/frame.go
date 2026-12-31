package game

import "github.com/wiktor-jedski/achtung/internal/wire"

// Frame returns immutable geometry. Only a delta read consumes the shared cursor;
// a reconnecting player must not take segments away from the rest of the room.
func (r *Round) Frame(full bool) *wire.Frame {
	trails := r.field.segments()
	f := &wire.Frame{Tick: r.tick, Open: r.open, Replace: full || r.replace, Trails: trails}
	if !full {
		if !r.replace {
			f.Trails = trails[r.cursor:]
		}
		r.cursor = len(trails)
		r.replace = false
	}
	f.Snakes = make([]*wire.Snake, 0, len(r.snakes))
	for i := range r.snakes {
		s := &r.snakes[i]
		if !s.alive {
			continue
		}
		pose := &wire.Snake{
			Player: s.ID, X: float32(s.pos.x), Y: float32(s.pos.y), Angle: float32(s.angle),
			Radius: float32(s.radius), Speed: float32(s.speed), Turn: float32(s.turn),
			Reversed: s.reversed, Protected: s.shield, Ack: s.ack,
		}
		if len(s.timers) != 0 {
			pose.Timers = make([]*wire.Timer, len(s.timers))
			for j, t := range s.timers {
				pose.Timers[j] = &wire.Timer{Effect: t.effect, Target: t.target, Remaining: t.until - r.tick, Duration: t.duration}
			}
		}
		f.Snakes = append(f.Snakes, pose)
	}
	if len(r.items) != 0 {
		f.Pickups = make([]*wire.Pickup, len(r.items))
		for j, p := range r.items {
			f.Pickups[j] = &wire.Pickup{X: float32(p.pos.x), Y: float32(p.pos.y), Radius: float32(p.radius), Effect: p.effect, Target: p.target, Remaining: p.until - r.tick}
		}
	}
	return f
}
