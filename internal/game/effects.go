package game

import (
	"slices"

	"github.com/wiktor-jedski/achtung/internal/wire"
)

type timer struct {
	effect          wire.Effect
	target          wire.Target
	until, duration uint32
}

// The target describes the pickup, not a second instance of its effect.
// Refresh the ring in place so older rings stay inside newer ones.
func (r *Round) apply(index int, t timer) {
	s := &r.snakes[index]
	for i := range s.timers {
		if s.timers[i].effect == t.effect {
			s.timers[i] = t
			return
		}
	}
	s.timers = append(s.timers, t)
	r.updateEffects(index)
}

// Derive from the base values, not the last multiplier. Opposites cancel
// even when their configured strengths are not reciprocal.
func (r *Round) updateEffects(index int) {
	s := &r.snakes[index]
	var active [wire.Effect_CLEAR]bool
	for _, t := range s.timers {
		active[t.effect] = true
	}
	v := r.settings.Values
	radius := r.diameter / 2
	if active[wire.Effect_LARGER] != active[wire.Effect_SMALLER] {
		if active[wire.Effect_LARGER] {
			radius *= v["largerFactor"]
		} else {
			radius *= v["smallerFactor"]
		}
	}
	if radius > s.radius {
		r.field.extendNeck(index, s.pos, radius)
	}
	s.radius = radius
	s.speed = r.baseSpeed
	if active[wire.Effect_FASTER] != active[wire.Effect_SLOWER] {
		if active[wire.Effect_FASTER] {
			s.speed *= v["fasterFactor"]
		} else {
			s.speed *= v["slowerFactor"]
		}
	}
	s.reversed = active[wire.Effect_REVERSE]
	s.shield = active[wire.Effect_SHIELD]
	s.interval = r.diameter * v["gapInterval"]
	if active[wire.Effect_GAPS] {
		s.interval /= v["gapsFactor"]
	}
}

// Expire before spawning so a pickup that ends now frees its slot now.
func (r *Round) upkeep() bool {
	r.items = slices.DeleteFunc(r.items, func(it item) bool { return it.until <= r.tick })
	var check, open bool
	for i := range r.snakes {
		s := &r.snakes[i]
		before := len(s.timers)
		if before == 0 {
			continue
		}
		s.timers = slices.DeleteFunc(s.timers, func(t timer) bool {
			if t.until <= r.tick {
				return true
			}
			if t.effect == wire.Effect_OPEN {
				open = true
			}
			return false
		})
		if len(s.timers) != before {
			radius, shield := s.radius, s.shield
			r.updateEffects(i)
			if s.radius != radius || s.shield != shield {
				check = true
			}
		}
	}
	if r.open != open {
		r.open = open
		check = true
	}
	elapsed := r.tick - r.warmup
	if r.settings.Pickups && elapsed%Hz == 0 && len(r.settings.Enabled) > 0 {
		v := r.settings.Values
		seconds, first := elapsed/Hz, uint32(v["firstSpawn"])
		if seconds >= first && (seconds-first)%uint32(v["spawnInterval"]) == 0 && len(r.items) < int(v["pickupLimit"]) {
			return r.spawnPickup() || check
		}
	}
	return check
}
