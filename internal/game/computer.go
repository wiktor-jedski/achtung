package game

import (
	"math"

	"github.com/wiktor-jedski/achtung/internal/wire"
)

const reaction = Hz / 10

// Decide from the previous poses, before anyone's input moves a head.
func (r *Round) steer(i int) int {
	s := &r.snakes[i]
	// Look far enough ahead to turn a corner, even at the slowest turn rate.
	horizon := math.Pi/(2*r.turnRate) + 2*reaction*step
	var shield, open float64
	for _, t := range s.timers {
		switch t.effect {
		case wire.Effect_SHIELD:
			shield = float64(t.until-r.tick) * step
		case wire.Effect_OPEN:
			open = float64(t.until-r.tick) * step
		}
	}
	var target vec
	nearest := .4 * .4
	for _, item := range r.items {
		d := item.pos.sub(s.pos)
		if d.norm2() >= nearest || !item.useful() || d.length() > s.speed*float64(item.until-r.tick)*step {
			continue
		}
		if shield == 0 && r.field.hit(i, s.pos, d, s.radius, 1) < 1 {
			continue
		}
		target, nearest = item.pos, d.norm2()
	}

	best, choice := math.Inf(-1), 0
	for _, turn := range [...]int{0, -1, 1} {
		p, angle := s.pos, s.angle
		const slices = 8
		dt := horizon / slices
		delta := float64(turn) * r.turnRate * dt
		score := horizon
		for k := range slices {
			// Approximate the arc with chords, then compare clear exits.
			y, x := math.Sincos(angle + delta/2)
			v := vec{x * s.speed, y * s.speed}
			angle += delta
			elapsed := float64(k) * dt
			if elapsed+dt > shield {
				hit := r.field.hit(i, p, v, s.radius, dt)
				if elapsed+dt > open {
					hit = min(hit, border(p.x, v.x, s.radius), border(p.y, v.y, s.radius))
				}
				for j := range r.snakes {
					o := &r.snakes[j]
					if i == j || !o.alive || o.shield || s.pairs&(1<<j) != 0 {
						continue
					}
					relative := p.sub(o.pos.add(o.velocity.scale(elapsed)))
					hit = min(hit, circle(relative, v.sub(o.velocity), s.radius+o.radius, dt))
				}
				if hit <= dt {
					score = elapsed + hit
					break
				}
			}
			p = p.add(v.scale(dt))
			p.x -= math.Floor(p.x)
			p.y -= math.Floor(p.y)
		}
		if score == horizon {
			// Prefer coasting to sustained turns unless a pickup is in reach.
			if turn == 0 {
				score += .03
			}
			if nearest < .4*.4 {
				score += 1 - p.sub(target).length()
			}
			score += min(.15, p.x, 1-p.x, p.y, 1-p.y)
		}
		if score > best {
			best, choice = score, turn
		}
	}
	if s.reversed {
		return -choice
	}
	return choice
}

func (it item) useful() bool {
	switch it.effect {
	case wire.Effect_SHIELD, wire.Effect_CLEAR, wire.Effect_OPEN:
		return true
	case wire.Effect_SMALLER, wire.Effect_SLOWER:
		return it.target == wire.Target_PERSONAL
	case wire.Effect_REVERSE, wire.Effect_LARGER, wire.Effect_FASTER, wire.Effect_GAPS:
		return it.target == wire.Target_OPPONENTS
	}
	return false
}
