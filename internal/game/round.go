package game

import (
	"math"
	"math/rand/v2"

	"github.com/wiktor-jedski/achtung/internal/wire"
)

func New(settings *wire.Settings, seed uint64, entrants []Entrant) *Round {
	v := settings.Values
	d := v["diameter"] / 100
	r := &Round{
		settings: settings, rng: rand.New(rand.NewPCG(seed, 0x412b491f)),
		warmup: uint32(v["warmup"]) * Hz, diameter: d, baseSpeed: 1 / v["crossing"],
		turnRate: v["turn"] * math.Pi / 180, gapWidth: d * v["gapWidth"],
		snakes: make([]snake, len(entrants)),
	}
	interval := d * v["gapInterval"]
	for i, player := range entrants {
		r.snakes[i] = snake{
			Entrant: player, alive: true, pos: vec{r.rng.Float64(), r.rng.Float64()},
			angle: r.rng.Float64() * 2 * math.Pi, radius: d / 2, speed: r.baseSpeed,
			gapStart: interval * r.rng.Float64(), interval: interval, period: interval,
		}
	}
	return r
}

func (r *Round) Tick() uint32 { return r.tick }

func (r *Round) Alive(player uint32) bool {
	for i := range r.snakes {
		if r.snakes[i].ID == player {
			return r.snakes[i].alive
		}
	}
	return false
}

func (r *Round) Remove(player uint32) {
	for i := range r.snakes {
		if r.snakes[i].ID == player {
			r.snakes[i].alive = false
			return
		}
	}
}

func (r *Round) settle() {
	if r.result.Ended {
		return
	}
	var survivor uint32
	for i := range r.snakes {
		s := &r.snakes[i]
		if !s.alive {
			continue
		}
		if survivor != 0 {
			return
		}
		survivor = s.ID
	}
	r.result = Result{true, survivor}
}

// Step turns once, then sweeps the resulting straight paths in event order.
func (r *Round) Step(inputs []Input) Result {
	warm := r.tick < r.warmup
	if i := int(r.tick % reaction); i < len(r.snakes) {
		s := &r.snakes[i]
		if s.Computer && s.alive {
			s.held = r.steer(i)
		}
	}
	for i := range r.snakes {
		s := &r.snakes[i]
		if !s.alive {
			continue
		}
		rate := r.turnRate
		if s.reversed {
			rate = -rate
		}
		s.turn = 0
		if s.Computer {
			s.turn = float64(s.held) * rate
		} else {
			for _, in := range inputs {
				if in.Player == s.ID {
					s.ack, s.turn = in.Seq, float64(in.Turn)*rate
					break
				}
			}
		}
		s.angle = math.Remainder(s.angle+s.turn*step, 2*math.Pi)
		y, x := math.Sincos(s.angle)
		s.velocity = vec{x * s.speed, y * s.speed}
		if warm {
			s.pos = s.pos.add(s.velocity.scale(step))
			s.pos.x -= math.Floor(s.pos.x)
			s.pos.y -= math.Floor(s.pos.y)
		}
	}
	r.settle()
	if !warm {
		r.move(step)
	}
	r.tick++
	if r.tick == r.warmup {
		r.activate()
	}
	if r.tick >= r.warmup && r.upkeep() {
		// Expired protection or restored size can make the current pose lethal.
		r.move(0)
	}
	return r.result
}

const (
	horizontal = 1 << iota
	vertical
)

func (s *snake) overlaps() uint8 {
	var mask uint8
	if s.pos.x <= s.radius || s.pos.x >= 1-s.radius {
		mask |= horizontal
	}
	if s.pos.y <= s.radius || s.pos.y >= 1-s.radius {
		mask |= vertical
	}
	return mask
}

func touching(a, b *snake) bool {
	radius := a.radius + b.radius
	return a.pos.sub(b.pos).norm2() <= radius*radius
}

func (r *Round) activate() {
	for i := range r.snakes {
		s := &r.snakes[i]
		s.edges = s.overlaps()
		for j := range i {
			if touching(s, &r.snakes[j]) {
				s.pairs |= 1 << j
				r.snakes[j].pairs |= 1 << i
			}
		}
	}
}

// The visible gap is measured between the rounded caps, not their centers.
func (r *Round) ink(s *snake) (bool, float64) {
	if s.period != s.interval {
		if s.distance < s.gapStart-s.radius {
			s.gapStart = s.distance + (s.gapStart-s.distance)*s.interval/s.period
		}
		s.period = s.interval
	}
	for s.distance+epsilon >= s.gapStart+r.gapWidth+s.radius {
		s.gapStart += s.interval
	}
	if before := s.gapStart - s.radius - s.distance; before > epsilon {
		return !s.shield, before / s.speed
	}
	return false, (s.gapStart + r.gapWidth + s.radius - s.distance) / s.speed
}

// A sweep ends at the next change of ink or wrap. No segment spans the field.
func (r *Round) horizon(remaining float64) (float64, uint8) {
	var drawing uint8
	for i := range r.snakes {
		s := &r.snakes[i]
		if !s.alive {
			continue
		}
		draw, until := r.ink(s)
		if draw {
			drawing |= 1 << i
		}
		remaining = min(remaining, until)
		if r.open || s.shield || s.edges&horizontal != 0 {
			remaining = min(remaining, wrapTime(s.pos.x, s.velocity.x))
		}
		if r.open || s.shield || s.edges&vertical != 0 {
			remaining = min(remaining, wrapTime(s.pos.y, s.velocity.y))
		}
	}
	return remaining, drawing
}

func wrapTime(x, v float64) float64 {
	if v > 0 {
		return max(0, (1-x)/v)
	}
	if v < 0 {
		return max(0, -x/v)
	}
	return math.Inf(1)
}

func wrap(x, v float64) float64 {
	if v > 0 && x >= 1-epsilon {
		return 0
	}
	if v < 0 && x <= epsilon {
		return 1
	}
	return x
}

func (r *Round) advance(dt float64, drawing uint8) {
	for i := range r.snakes {
		s := &r.snakes[i]
		if !s.alive {
			continue
		}
		end := s.pos.add(s.velocity.scale(dt))
		if drawing&(1<<i) != 0 && dt > 0 {
			r.field.add(i, s, end)
		}
		s.pos = end
		s.distance += s.speed * dt
		if r.open || s.shield || s.edges&horizontal != 0 {
			s.pos.x = wrap(end.x, s.velocity.x)
		}
		if r.open || s.shield || s.edges&vertical != 0 {
			s.pos.y = wrap(end.y, s.velocity.y)
		}
		if s.edges != 0 {
			s.edges &= s.overlaps()
		}
	}
	// Process all new ink before separating heads that overlapped at activation.
	for i := range r.snakes {
		s := &r.snakes[i]
		if !s.alive {
			continue
		}
		r.field.detach(i, s.pos, s.radius)
		for j := 0; s.pairs != 0 && j < i; j++ {
			if s.pairs&(1<<j) != 0 && !touching(s, &r.snakes[j]) {
				s.pairs &^= 1 << j
				r.snakes[j].pairs &^= 1 << i
			}
		}
	}
}
