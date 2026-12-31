package game

import (
	"math"
	"testing"

	"github.com/wiktor-jedski/achtung/internal/rules"
	"github.com/wiktor-jedski/achtung/internal/wire"
)

type start struct{ x, y, angle float64 }

// Script the last warm-up pose for sub-millisecond cases that a random spawn
// cannot reliably produce. All contacts, movement and results use real steps.
func scenario(settings *wire.Settings, starts ...start) *Round {
	players := make([]Entrant, len(starts))
	for i := range players {
		players[i] = Entrant{uint32(i + 1), uint32(i + 1), false}
	}
	r := New(settings, 23, players)
	for range uint32(settings.Values["warmup"])*Hz - 1 {
		r.Step(nil)
	}
	for i, p := range starts {
		s := &r.snakes[i]
		y, x := math.Sincos(p.angle)
		s.angle = p.angle
		s.pos = vec{p.x - x*s.speed*step, p.y - y*s.speed*step}
		s.gapStart = .2
	}
	r.Step(nil)
	return r
}

func TestOverlappingStartsCanSeparateButOldTrailsRemainLethal(t *testing.T) {
	t.Parallel()
	r := scenario(rules.Defaults(), start{.5, .5, 0}, start{.5, .5, math.Pi})
	for range 20 {
		if r.Step(nil).Ended {
			t.Fatal("heads touching at activation could not move apart")
		}
	}
	// A full turn returns the first head to its own earlier path.
	for range 2 * Hz {
		if outcome := r.Step([]Input{{Player: 1, Turn: 1}}); outcome.Ended {
			if outcome.Winner != 2 || r.Alive(1) || len(r.Frame(true).Trails) == 0 {
				t.Fatal("returning to old ink did not leave the opponent and trails intact")
			}
			return
		}
	}
	t.Fatal("a separated neck still granted immunity")
}
func TestSubtickResultSurvivesLaterDeath(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		delay  float64
		winner uint32
	}{{.0001, 0}, {.00011, 2}} {
		r := scenario(rules.Defaults(), start{.995 - .125*.002, .25, 0}, start{.995 - .125*(.002+tc.delay), .75, 0})
		result := r.Step(nil)
		if !result.Ended || result.Winner != tc.winner || len(r.Frame(true).Snakes) != 0 {
			t.Fatalf("%.2f ms: %+v, wanted winner %d with both heads gone", tc.delay*1000, result, tc.winner)
		}
		if r.Step(nil) != result {
			t.Fatal("outcome changed during result play")
		}
	}
}

func TestSharedShieldPrecedesTiedHeadImpact(t *testing.T) {
	t.Parallel()
	for _, delay := range []float64{.00005, .00015} {
		r := scenario(rules.Defaults(), start{.495 - .00025, .5, 0}, start{.505 + .00025, .5, math.Pi})
		// Each head first enters the visible pickup disk just after head contact.
		dx := .005 - .125*delay
		r.items = []item{{effect: wire.Effect_SHIELD, target: wire.Target_PERSONAL, pos: vec{.5, .5 + math.Sqrt(.025*.025-dx*dx)}, radius: .02, until: r.tick + Hz}}
		outcome := r.Step(nil)
		frame := r.Frame(true)
		if delay < .0001 {
			if outcome.Ended || len(frame.Snakes) != 2 || len(frame.Pickups) != 0 || !frame.Snakes[0].Protected || !frame.Snakes[1].Protected {
				t.Fatal("tied collectors did not share protection before the head collision")
			}
		} else if !outcome.Ended || outcome.Winner != 0 || len(frame.Snakes) != 0 || len(frame.Pickups) != 1 {
			t.Fatal("a later pickup reversed an earlier collision")
		}
	}
}

func TestFastHeadSweepsSolidTrailButPassesGap(t *testing.T) {
	t.Parallel()
	for _, gap := range []bool{false, true} {
		settings := rules.Defaults()
		settings.Values["diameter"], settings.Values["crossing"] = .5, 4
		settings.Values["smallerFactor"], settings.Values["fasterFactor"] = .25, 3
		r := scenario(settings, start{.5, .5, 0}, start{.503, .509375, -math.Pi / 2})
		if gap {
			r.snakes[0].gapStart = .0008
		}
		for _, effect := range []wire.Effect{wire.Effect_FASTER, wire.Effect_SMALLER} {
			r.items = append(r.items, item{effect: effect, target: wire.Target_GLOBAL, pos: vec{.5, .5}, radius: .01, until: r.tick + Hz})
		}
		if r.Step(nil).Ended {
			t.Fatal("heads died before the crossing")
		}
		// The second head clears the whole trail between successive tick poses.
		result := r.Step(nil)
		if !r.Alive(1) || r.Alive(2) != gap || result.Ended == gap || !gap && result.Winner != 1 {
			t.Fatalf("gap=%v: crossing produced %+v", gap, result)
		}
	}
}

func TestWarmupWrapExemptionEndsAfterSeparation(t *testing.T) {
	t.Parallel()
	settings := rules.Defaults()
	settings.Values["turn"] = 360
	r := scenario(settings, start{.9995, .3, 0}, start{.3, .7, 0})
	for range 8 {
		r.Step(nil)
	}
	frame := r.Frame(true)
	if len(frame.Snakes) != 2 || frame.Snakes[0].X <= .005 || frame.Snakes[0].X >= .01 {
		t.Fatal("activation killed a wrapping head")
	}
	for _, segment := range frame.Trails {
		if math.Abs(float64(segment.EndX-segment.X)) > .002 {
			t.Fatal("a wrap painted a trail across the field")
		}
	}
	for range 70 {
		if result := r.Step([]Input{{Player: 1, Turn: 1}}); result.Ended {
			if result.Winner != 2 {
				t.Fatalf("unexpected result %+v", result)
			}
			return
		}
	}
	t.Fatal("the cleared edge remained safe after turning back")
}
