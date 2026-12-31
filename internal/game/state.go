// Package game simulates one seeded round. All lengths are fractions of the field.
package game

import (
	"math"
	"math/rand/v2"

	"github.com/wiktor-jedski/achtung/internal/wire"
)

const (
	Hz      = 120
	step    = 1.0 / Hz
	tie     = 0.0001 // seconds
	epsilon = 1e-12
)

type Entrant struct {
	ID, Color uint32
	Computer  bool
}
type Input struct {
	Player uint32
	Turn   int
	Seq    uint32
}
type Result struct {
	Ended  bool
	Winner uint32
}

type vec struct{ x, y float64 }

func (p vec) add(q vec) vec       { return vec{p.x + q.x, p.y + q.y} }
func (p vec) sub(q vec) vec       { return vec{p.x - q.x, p.y - q.y} }
func (p vec) scale(k float64) vec { return vec{p.x * k, p.y * k} }
func (p vec) dot(q vec) float64   { return p.x*q.x + p.y*q.y }
func (p vec) norm2() float64      { return p.dot(p) }
func (p vec) length() float64     { return math.Sqrt(p.norm2()) }

type snake struct {
	Entrant
	alive                      bool
	pos, velocity              vec
	angle, turn, radius, speed float64
	ack                        uint32
	// Distance already travelled, and the next visible gap's start and spacing.
	distance, gapStart, interval, period float64
	edges                                uint8
	pairs                                uint8
	reversed, shield                     bool
	timers                               []timer
	held                                 int
}

type Round struct {
	settings                                *wire.Settings
	rng                                     *rand.Rand
	tick, warmup                            uint32
	diameter, baseSpeed, turnRate, gapWidth float64
	snakes                                  []snake
	field                                   trailIndex
	items                                   []item
	open                                    bool
	result                                  Result
	cursor                                  int
	replace                                 bool
}
