package game

import "math"

// circle sweeps p+v*t against a disk at the origin.
func circle(p, v vec, radius, limit float64) float64 {
	d2 := p.norm2()
	if d2 <= (radius+epsilon)*(radius+epsilon) {
		return 0
	}
	approach := -p.dot(v)
	if approach <= 0 {
		return math.Inf(1)
	}
	// Use the perpendicular miss distance to avoid cancellation on long sweeps.
	cross := p.x*v.y - p.y*v.x
	r2 := radius * radius
	bound := v.norm2() * r2
	disc := bound - cross*cross
	if disc < -epsilon*bound {
		return math.Inf(1)
	}
	// Rationalize the entry root for points close to the rim.
	t := (d2 - r2) / (approach + math.Sqrt(max(0, disc)))
	if t > limit+epsilon {
		return math.Inf(1)
	}
	return min(t, limit)
}

// sweepSegment sweeps against a finite capsule. For fresh ink the far end
// advances from a to a+d*t instead of staying at a+d.
func sweepSegment(p, v, a, d vec, radius, limit float64, fresh bool) float64 {
	p = p.sub(a)
	length2 := d.norm2()
	if length2 == 0 {
		return circle(p, v, radius, limit)
	}
	offset := p.x*d.y - p.y*d.x
	length := math.Sqrt(length2)
	t := 0.0
	if math.Abs(offset) > (radius+epsilon)*length {
		rate := v.x*d.y - v.y*d.x
		if offset*rate >= 0 {
			return math.Inf(1)
		}
		t = (math.Copysign(radius*length, offset) - offset) / rate
		if t > limit+epsilon {
			return math.Inf(1)
		}
		t = min(t, limit)
	}
	// At entry into the infinite strip, a point outside the segment must
	// meet the corresponding round cap before it can reach the side.
	along := p.add(v.scale(t)).dot(d)
	if along < 0 {
		return circle(p, v, radius, limit)
	}
	if fresh {
		if along >= t*length2 {
			// The moving front is a head-to-head contact, handled by the pair.
			return math.Inf(1)
		}
	} else if along > length2 {
		return circle(p.sub(d), v, radius, limit)
	}
	return t
}

func growing(p, v, origin, velocity vec, radius, limit float64) float64 {
	return sweepSegment(p, v, origin, velocity, radius, limit, true)
}

func pointSegDist2(p, a, b vec) float64 {
	d, q := b.sub(a), p.sub(a)
	along := q.dot(d)
	if along <= 0 {
		return q.norm2()
	}
	length2 := d.norm2()
	if along >= length2 {
		return p.sub(b).norm2()
	}
	return q.sub(d.scale(along / length2)).norm2()
}
