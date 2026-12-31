package game

import "math"

// A closed border kills on contact with the rim, not the head center.
func border(x, v, radius float64) float64 {
	if x <= radius || x >= 1-radius {
		return 0
	}
	if v < 0 {
		return (radius - x) / v
	}
	if v > 0 {
		return (1 - radius - x) / v
	}
	return math.Inf(1)
}

// Each hazard contributes only its first contact. The earliest group can change
// the rest of the sweep (for example, clearing every trail or gaining a shield).
func (r *Round) hazards(limit float64, drawing uint8, deaths *[8]float64) float64 {
	first := math.Inf(1)
	for i := range r.snakes {
		a := &r.snakes[i]
		deaths[i] = math.Inf(1)
		if !a.alive || a.shield {
			continue
		}
		hit := r.field.hit(i, a.pos, a.velocity, a.radius, limit)
		if !r.open {
			if a.edges&horizontal == 0 {
				hit = min(hit, border(a.pos.x, a.velocity.x, a.radius))
			}
			if a.edges&vertical == 0 {
				hit = min(hit, border(a.pos.y, a.velocity.y, a.radius))
			}
		}
		for j := range i {
			b := &r.snakes[j]
			if !b.alive || b.shield || a.pairs&(1<<j) != 0 {
				continue
			}
			radius := a.radius + b.radius
			at := circle(a.pos.sub(b.pos), a.velocity.sub(b.velocity), radius, limit)
			hit = min(hit, at)
			deaths[j] = min(deaths[j], at)
			if drawing&(1<<j) != 0 {
				hit = min(hit, growing(a.pos, a.velocity, b.pos, b.velocity, radius, limit))
			}
			if drawing&(1<<i) != 0 {
				deaths[j] = min(deaths[j], growing(b.pos, b.velocity, a.pos, a.velocity, radius, limit))
				first = min(first, deaths[j])
			}
		}
		deaths[i] = hit
		first = min(first, hit)
	}
	return first
}

// Separate the search from collection: all tied collectors see the same item.
func (r *Round) pickups(limit float64, times *[20][8]float64) float64 {
	first := math.Inf(1)
	for j := range r.items {
		item := &r.items[j]
		for i := range r.snakes {
			s := &r.snakes[i]
			if !s.alive {
				continue
			}
			at := circle(s.pos.sub(item.pos), s.velocity, s.radius+item.radius, limit)
			times[j][i] = at
			first = min(first, at)
		}
	}
	return first
}

func (r *Round) applyPickups(until float64, times *[20][8]float64) {
	for j := len(r.items) - 1; j >= 0; j-- {
		var collectors uint8
		for i := range r.snakes {
			if r.snakes[i].alive && times[j][i] <= until {
				collectors |= 1 << i
			}
		}
		if collectors != 0 {
			r.collect(j, collectors)
		}
	}
	for i := range r.snakes {
		s := &r.snakes[i]
		if !s.alive {
			continue
		}
		y, x := math.Sincos(s.angle)
		s.velocity = vec{x * s.speed, y * s.speed}
	}
}

func (r *Round) move(remaining float64) {
	var deaths [8]float64
	var times [20][8]float64
	for {
		limit, drawing := r.horizon(remaining)
		death := r.hazards(limit, drawing, &deaths)
		pickup := r.pickups(limit, &times)
		first := min(death, pickup)
		if first > limit+epsilon {
			if limit > 0 || remaining > 0 {
				r.advance(limit, drawing)
			}
			if remaining <= limit {
				return
			}
			remaining -= limit
			continue
		}
		dt := min(first, limit)
		if dt > 0 {
			r.advance(dt, drawing)
			remaining -= dt
		}
		until := first + tie + epsilon
		if pickup <= until {
			r.applyPickups(until, &times)
			// Recompute at the same instant even at the last point of a tick.
			continue
		}
		for i := range r.snakes {
			if deaths[i] <= until {
				r.snakes[i].alive = false
			}
		}
		r.settle()
		if remaining <= 0 {
			return
		}
	}
}
