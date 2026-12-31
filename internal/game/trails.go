package game

import (
	"math"
	"math/bits"

	"github.com/wiktor-jedski/achtung/internal/wire"
)

const gridSize = 32

type ink struct {
	a, b     vec
	radius   float64
	attached uint8 // The owner and any heads still overlapping it from warm-up.
	seen     uint64
}

// The grid and attached lists store indices, not pointers into a growing slice.
type trailIndex struct {
	lines    []ink
	geometry []*wire.Segment
	cells    [gridSize * gridSize][]int
	neck     [8][]int
	query    uint64
}

// Ink occupies cells out to its own radius. Each sweep supplies the other radius.
func cellBounds(a, b vec, radius float64) (left, top, right, bottom int) {
	cell := func(x float64) int { return min(gridSize-1, max(0, int(x*gridSize))) }
	radius += epsilon
	return cell(min(a.x, b.x) - radius), cell(min(a.y, b.y) - radius),
		cell(max(a.x, b.x) + radius), cell(max(a.y, b.y) + radius)
}

func (f *trailIndex) add(attached uint8, a, b vec, radius float64, color uint32) {
	id := len(f.lines)
	f.lines = append(f.lines, ink{a: a, b: b, radius: radius, attached: attached})
	for mask := attached; mask != 0; mask &= mask - 1 {
		i := bits.TrailingZeros8(mask)
		f.neck[i] = append(f.neck[i], id)
	}
	f.geometry = append(f.geometry, &wire.Segment{
		Color: color, Radius: float32(radius), X: float32(a.x), Y: float32(a.y),
		EndX: float32(b.x), EndY: float32(b.y),
	})
	left, top, right, bottom := cellBounds(a, b, radius)
	for y := top; y <= bottom; y++ {
		for x := left; x <= right; x++ {
			cell := &f.cells[y*gridSize+x]
			*cell = append(*cell, id)
		}
	}
}

func (f *trailIndex) segments() []*wire.Segment { return f.geometry }
func (f *trailIndex) clear()                    { *f = trailIndex{} }

// A straight sweep starting inside a capsule cannot leave and enter it again.
// Separation is permanent, even if a later pickup increases the head radius.
func (f *trailIndex) detach(owner int, pos vec, radius float64) {
	attached := f.neck[owner][:0]
	for _, id := range f.neck[owner] {
		s := &f.lines[id]
		r := s.radius + radius + epsilon
		if pointSegDist2(pos, s.a, s.b) <= r*r {
			attached = append(attached, id)
		} else {
			s.attached &^= 1 << owner
		}
	}
	f.neck[owner] = attached
}

func (f *trailIndex) hit(owner int, p, v vec, radius, limit float64) float64 {
	return f.sweep(1<<owner, p, v, radius, limit)
}

func (f *trailIndex) near(p vec, clearance float64) bool {
	return f.sweep(0, p, vec{}, clearance, 0) == 0
}

func (f *trailIndex) sweep(exempt uint8, p, v vec, radius, limit float64) float64 {
	best := math.Inf(1)
	left, top, right, bottom := cellBounds(p, p.add(v.scale(limit)), radius)
	f.query++
	for y := top; y <= bottom; y++ {
		for x := left; x <= right; x++ {
			for _, id := range f.cells[y*gridSize+x] {
				s := &f.lines[id]
				if s.seen == f.query || s.attached&exempt != 0 {
					continue
				}
				s.seen = f.query
				r := s.radius + radius
				if limit == 0 {
					if pointSegDist2(p, s.a, s.b) <= (r+epsilon)*(r+epsilon) {
						return 0
					}
					continue
				}
				best = min(best, sweepSegment(p, v, s.a, s.b.sub(s.a), r, min(limit, best), false))
				if best == 0 {
					return 0
				}
			}
		}
	}
	return best
}
