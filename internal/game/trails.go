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
	previous uint32
	seen     uint64
}

// The grid and attached lists store indices, not pointers into a growing slice.
type trailIndex struct {
	lines    []ink
	geometry []*wire.Segment
	cells    [gridSize * gridSize][]int
	neck     [8][]int
	tip      [8]uint32 // One-based links to each owner's ink. Zero ends a chain.
	query    uint64
}

// Ink occupies cells out to its own radius. Each sweep supplies the other radius.
func cellBounds(a, b vec, radius float64) (left, top, right, bottom int) {
	cell := func(x float64) int { return min(gridSize-1, max(0, int(x*gridSize))) }
	radius += epsilon
	return cell(min(a.x, b.x) - radius), cell(min(a.y, b.y) - radius),
		cell(max(a.x, b.x) + radius), cell(max(a.y, b.y) + radius)
}

func (f *trailIndex) add(owner int, s *snake, b vec) {
	a, radius := s.pos, s.radius
	attached := s.pairs | 1<<owner
	id := len(f.lines)
	f.lines = append(f.lines, ink{a: a, b: b, radius: radius, attached: attached, previous: f.tip[owner]})
	f.tip[owner] = uint32(id + 1)
	for mask := attached; mask != 0; mask &= mask - 1 {
		i := bits.TrailingZeros8(mask)
		f.neck[i] = append(f.neck[i], id)
	}
	f.geometry = append(f.geometry, &wire.Segment{
		Color: s.Color, Radius: float32(radius), X: float32(a.x), Y: float32(a.y),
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

func (s *ink) touches(pos vec, radius float64) bool {
	r := s.radius + radius + epsilon
	return pointSegDist2(pos, s.a, s.b) <= r*r
}

// Growth can cover more of the attached neck. Stop at the first gap, wrap
// or piece outside the new head, even if an older loop comes back into reach.
func (f *trailIndex) extendNeck(owner int, pos vec, radius float64) {
	tip := f.tip[owner]
	bit := uint8(1 << owner)
	if tip == 0 || f.lines[tip-1].attached&bit == 0 {
		return
	}
	line := &f.lines[tip-1]
	for line.previous != 0 {
		id := int(line.previous - 1)
		prev := &f.lines[id]
		if prev.b != line.a || !prev.touches(pos, radius) {
			break
		}
		if prev.attached&bit == 0 {
			prev.attached |= bit
			f.neck[owner] = append(f.neck[owner], id)
		}
		line = prev
	}
}

// A straight sweep starting inside a capsule cannot leave and enter it again.
func (f *trailIndex) detach(owner int, pos vec, radius float64) {
	attached := f.neck[owner][:0]
	for _, id := range f.neck[owner] {
		s := &f.lines[id]
		if s.touches(pos, radius) {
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
				if limit == 0 {
					if s.touches(p, radius) {
						return 0
					}
					continue
				}
				best = min(best, sweepSegment(p, v, s.a, s.b.sub(s.a), s.radius+radius, min(limit, best), false))
				if best == 0 {
					return 0
				}
			}
		}
	}
	return best
}
