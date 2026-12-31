package game

import (
	"slices"

	"github.com/wiktor-jedski/achtung/internal/wire"
)

type item struct {
	effect wire.Effect
	target wire.Target
	until  uint32
	pos    vec
	radius float64
}

var allTargets = []wire.Target{wire.Target_PERSONAL, wire.Target_OPPONENTS, wire.Target_GLOBAL}

var pickupRules = [...]struct {
	weight   int
	duration string
	targets  []wire.Target
}{
	wire.Effect_LARGER:  {12, "largerSeconds", allTargets},
	wire.Effect_SMALLER: {12, "smallerSeconds", allTargets},
	wire.Effect_REVERSE: {8, "reverseSeconds", []wire.Target{wire.Target_OPPONENTS, wire.Target_GLOBAL}},
	wire.Effect_SHIELD:  {8, "shieldSeconds", []wire.Target{wire.Target_PERSONAL}},
	wire.Effect_OPEN:    {10, "openSeconds", []wire.Target{wire.Target_GLOBAL}},
	wire.Effect_FASTER:  {14, "fasterSeconds", allTargets},
	wire.Effect_SLOWER:  {14, "slowerSeconds", allTargets},
	wire.Effect_GAPS:    {14, "gapsSeconds", allTargets},
	wire.Effect_CLEAR:   {8, "", []wire.Target{wire.Target_GLOBAL}},
}

func (r *Round) collect(index int, collectors uint8) {
	it := r.items[index]
	r.items = slices.Delete(r.items, index, index+1)
	if it.effect == wire.Effect_CLEAR {
		r.field.clear()
		r.cursor = 0
		r.replace = true
		return
	}
	if it.effect == wire.Effect_OPEN {
		r.open = true
	}
	recipients := collectors
	switch it.target {
	case wire.Target_OPPONENTS:
		recipients = ^collectors
	case wire.Target_GLOBAL:
		recipients = 0xff
	}
	duration := uint32(r.settings.Values[pickupRules[it.effect].duration]) * Hz
	t := timer{effect: it.effect, target: it.target, until: r.tick + duration, duration: duration}
	for i := range r.snakes {
		s := &r.snakes[i]
		if s.alive && recipients&(1<<i) != 0 {
			r.apply(i, t)
		}
	}
}

func (r *Round) spawnPickup() bool {
	radius := 2 * r.diameter
	edge := radius + 5*r.diameter
	for range 50 {
		p := vec{edge + (1-2*edge)*r.rng.Float64(), edge + (1-2*edge)*r.rng.Float64()}
		if !r.pickupClear(p, radius) {
			continue
		}
		var total int
		for _, effect := range r.settings.Enabled {
			total += pickupRules[effect].weight
		}
		roll := r.rng.IntN(total)
		for _, effect := range r.settings.Enabled {
			rule := pickupRules[effect]
			roll -= rule.weight
			if roll < 0 {
				r.items = append(r.items, item{
					effect: effect, target: rule.targets[r.rng.IntN(len(rule.targets))],
					until: r.tick + uint32(r.settings.Values["lifetime"])*Hz,
					pos:   p, radius: radius,
				})
				return true
			}
		}
	}
	return false
}

func (r *Round) pickupClear(p vec, radius float64) bool {
	gap := radius + 10*r.diameter
	for i := range r.snakes {
		s := &r.snakes[i]
		clearance := gap + s.radius
		if s.alive && p.sub(s.pos).norm2() < clearance*clearance {
			return false
		}
	}
	for i := range r.items {
		other := &r.items[i]
		clearance := gap + other.radius
		if p.sub(other.pos).norm2() < clearance*clearance {
			return false
		}
	}
	return !r.field.near(p, radius+2*r.diameter)
}
