package game

import (
	"math"
	"testing"

	"github.com/wiktor-jedski/achtung/internal/rules"
	"github.com/wiktor-jedski/achtung/internal/wire"
)

// Start on straight, separate lanes. The first automatic spawn is after the replay.
func effectLanes() *Round {
	settings := rules.Defaults()
	v := settings.Values
	v["warmup"], v["firstSpawn"] = 1, 15
	v["largerSeconds"], v["smallerSeconds"] = 1, 1
	v["fasterSeconds"], v["slowerSeconds"] = 1, 1
	v["reverseSeconds"], v["openSeconds"], v["gapsSeconds"] = 1, 1, 1
	v["gapWidth"], v["gapInterval"] = 1, 10
	r := New(settings, 31, []Entrant{{15, 1, false}, {73, 2, false}, {29, 3, false}})
	for range Hz {
		r.Step(nil)
	}
	for i := range r.snakes {
		s := &r.snakes[i]
		s.pos, s.angle, s.gapStart = vec{.2, .2 + .3*float64(i)}, 0, .1
	}
	return r
}

// Put the near rim half a step ahead so collection requires a sweep.
func takeEffect(t *testing.T, r *Round, effect wire.Effect, target wire.Target) *wire.Frame {
	t.Helper()
	s := &r.snakes[0]
	p := vec{s.pos.x + s.radius + .02 + s.speed*step/2, s.pos.y}
	r.items = []item{{effect: effect, target: target, pos: p, radius: .02, until: r.tick + Hz}}
	r.Step(nil)
	f := r.Frame(true)
	if len(f.Pickups) != 0 || len(f.Snakes) != 3 {
		t.Fatalf("%v/%v: %d uncollected, %d heads", effect, target, len(f.Pickups), len(f.Snakes))
	}
	return f
}

func TestGrowthOnExistingTrails(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		target wire.Target
		want   [3]float32
	}{
		{wire.Target_PERSONAL, [3]float32{.0075, .005, .005}},
		{wire.Target_OPPONENTS, [3]float32{.005, .0075, .0075}},
		{wire.Target_GLOBAL, [3]float32{.0075, .0075, .0075}},
	} {
		t.Run(tc.target.String(), func(t *testing.T) {
			r := effectLanes()
			for range 20 {
				r.Step(nil)
			}
			f := takeEffect(t, r, wire.Effect_LARGER, tc.target)
			for i, head := range f.Snakes {
				if head.Radius != tc.want[i] || head.Protected {
					t.Fatalf("wrong size or protection for player %d: %v", head.Player, head)
				}
			}
			for range 20 {
				r.Step(nil)
			}
			if len(r.Frame(true).Snakes) != 3 {
				t.Fatal("a growing head hit its own neck in a clear lane")
			}
		})
	}
}

func TestSmallerExpiryRestoresSizeOnAnExistingTrail(t *testing.T) {
	t.Parallel()
	r := effectLanes()
	takeEffect(t, r, wire.Effect_SMALLER, wire.Target_PERSONAL)
	for range Hz - 1 {
		r.Step(nil)
	}
	f := r.Frame(true)
	if len(f.Snakes) != 3 || f.Snakes[0].Radius != .005 || len(f.Snakes[0].Timers) != 0 {
		t.Fatal("return to normal size killed the snake or left it small")
	}
}

func TestGrowthStillHitsAnEarlierLoop(t *testing.T) {
	t.Parallel()
	r := scenario(rules.Defaults(), start{.25, .25, 0}, start{.5, .75, 0})
	r.snakes[0].gapStart = .29
	// Eleven ticks short of a full turn, only a larger head reaches the start.
	for range 2*Hz - 11 {
		r.Step([]Input{{Player: 1, Turn: 1}})
	}
	if !r.Alive(1) {
		t.Fatal("the normal head did not clear its starting point")
	}
	r.items = []item{{effect: wire.Effect_LARGER, target: wire.Target_PERSONAL, pos: r.snakes[0].pos, radius: .02, until: r.tick + Hz}}
	result := r.Step(nil)
	if !result.Ended || result.Winner != 2 || r.Alive(1) || len(r.Frame(true).Pickups) != 0 {
		t.Fatal("the enlarged head survived its old trail")
	}
}

func TestBlockedSpawnWaitsForNextSlot(t *testing.T) {
	t.Parallel()
	settings := rules.Defaults()
	settings.Enabled = []wire.Effect{wire.Effect_OPEN}
	v := settings.Values
	v["diameter"], v["crossing"], v["warmup"] = 2, 20, 1
	v["firstSpawn"], v["spawnInterval"] = 1, 1
	players := make([]Entrant, 8)
	for i := range players {
		players[i] = Entrant{uint32(i + 1), uint32(i + 1), false}
	}
	r := New(settings, 42, players)
	for range Hz {
		r.Step(nil)
	}
	// Eight parallel lanes cover every legal center with head clearance disks.
	for i := range r.snakes {
		s := &r.snakes[i]
		s.pos = vec{.27 + .36*float64(i%2), .23 + .18*float64(i/2)}
		s.angle = 0
	}
	for range Hz {
		r.Step(nil)
	}
	if f := r.Frame(true); len(f.Pickups) != 0 || len(f.Snakes) != 8 {
		t.Fatal("blocked spawn did not skip its slot")
	}
	for _, player := range players[2:] {
		r.Remove(player.ID)
	}
	for range Hz - 1 {
		r.Step(nil)
	}
	if len(r.Frame(true).Pickups) != 0 {
		t.Fatal("blocked spawn retried off schedule")
	}
	r.Step(nil)
	items := r.Frame(true).Pickups
	if len(items) != 1 || items[0].Effect != wire.Effect_OPEN || items[0].Target != wire.Target_GLOBAL || items[0].Remaining != 15*Hz {
		t.Fatalf("wrong first available spawn: %v", items)
	}
}

func TestTiedCollectorsAcrossPickupVariants(t *testing.T) {
	t.Parallel()
	for _, group := range []struct {
		target     wire.Target
		recipients uint8
		effects    []wire.Effect
	}{
		{wire.Target_PERSONAL, 0b101, []wire.Effect{wire.Effect_LARGER, wire.Effect_SMALLER, wire.Effect_SHIELD, wire.Effect_FASTER, wire.Effect_SLOWER, wire.Effect_GAPS}},
		{wire.Target_OPPONENTS, 0b010, []wire.Effect{wire.Effect_LARGER, wire.Effect_SMALLER, wire.Effect_REVERSE, wire.Effect_FASTER, wire.Effect_SLOWER, wire.Effect_GAPS}},
		{wire.Target_GLOBAL, 0b111, []wire.Effect{wire.Effect_LARGER, wire.Effect_SMALLER, wire.Effect_REVERSE, wire.Effect_OPEN, wire.Effect_FASTER, wire.Effect_SLOWER, wire.Effect_GAPS, wire.Effect_CLEAR}},
	} {
		for _, effect := range group.effects {
			r := effectLanes()
			r.snakes[2].pos.y = .23
			if effect == wire.Effect_CLEAR {
				for range 10 {
					r.Step(nil)
				}
				if len(r.Frame(false).Trails) == 0 {
					t.Fatal("no trail to clear")
				}
			}
			x := r.snakes[0].pos.x
			r.items = []item{{effect: effect, target: group.target, pos: vec{x, .215}, radius: .02, until: r.tick + Hz}}
			r.Step(nil)
			f := r.Frame(false)
			if len(f.Pickups) != 0 || len(f.Snakes) != 3 || f.Open != (effect == wire.Effect_OPEN) {
				t.Fatalf("%v/%v: unexpected collection result %v", effect, group.target, f)
			}
			if effect == wire.Effect_CLEAR {
				if !f.Replace || len(f.Trails) == 0 {
					t.Fatal("clear did not replace old trails with new ink")
				}
				for _, line := range r.Frame(true).Trails {
					if line.X < float32(x) {
						t.Fatal("clear retained an earlier trail")
					}
				}
			}
			for i, head := range f.Snakes {
				if group.recipients&(1<<i) == 0 || effect == wire.Effect_CLEAR {
					if len(head.Timers) != 0 {
						t.Fatalf("%v/%v affected player %d", effect, group.target, head.Player)
					}
				} else if len(head.Timers) != 1 || head.Timers[0].Effect != effect || head.Timers[0].Target != group.target {
					t.Fatalf("%v/%v: wrong rings on player %d: %v", effect, group.target, head.Player, head.Timers)
				}
			}
		}
	}
}

func TestShieldExpiryChecksBorderBeforeNextStep(t *testing.T) {
	t.Parallel()
	r := effectLanes()
	// In five seconds this head reaches x=.997, inside the closed rim.
	r.snakes[0].pos.x = .372
	takeEffect(t, r, wire.Effect_SHIELD, wire.Target_PERSONAL)
	for range 5*Hz - 2 {
		r.Step(nil)
	}
	if !r.Alive(15) {
		t.Fatal("border killed a protected head")
	}
	r.Step(nil)
	if r.Alive(15) {
		t.Fatal("head survived the closed border on the expiry tick")
	}
}

func TestOppositesExpireInBothOrders(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		first, second                                      wire.Effect
		firstRadius, firstSpeed, secondRadius, secondSpeed float32
	}{
		{wire.Effect_LARGER, wire.Effect_SMALLER, .0075, .125, .0025, .125},
		{wire.Effect_SMALLER, wire.Effect_LARGER, .0025, .125, .0075, .125},
		{wire.Effect_FASTER, wire.Effect_SLOWER, .005, .1875, .005, .0625},
		{wire.Effect_SLOWER, wire.Effect_FASTER, .005, .0625, .005, .1875},
	} {
		r := effectLanes()
		// A longer protection timer must survive both expiries.
		takeEffect(t, r, wire.Effect_SHIELD, wire.Target_PERSONAL)
		a := takeEffect(t, r, tc.first, wire.Target_PERSONAL).Snakes[0]
		if a.Radius != tc.firstRadius || a.Speed != tc.firstSpeed || !a.Protected {
			t.Fatalf("%v did not stack with protection: %v", tc.first, a)
		}
		for range 29 {
			r.Step(nil)
		}
		b := takeEffect(t, r, tc.second, wire.Target_PERSONAL).Snakes[0]
		if b.Speed != .125 || b.Radius != .005 || len(b.Timers) != 3 || b.Timers[1].Effect != tc.first || b.Timers[2].Effect != tc.second {
			t.Fatalf("%v then %v: cancellation lost a ring or changed the base pose: %v", tc.first, tc.second, b)
		}
		for range Hz - 31 {
			r.Step(nil)
		}
		c := r.Frame(true).Snakes[0]
		if c.Radius != tc.secondRadius || c.Speed != tc.secondSpeed || len(c.Timers) != 2 || c.Timers[1].Remaining != 30 {
			t.Fatalf("%v did not resume after %v: %v", tc.second, tc.first, c)
		}
		for range 30 {
			r.Step(nil)
		}
		d := r.Frame(true).Snakes[0]
		if d.Speed != .125 || d.Radius != .005 || !d.Protected || len(d.Timers) != 1 {
			t.Fatalf("%v did not restore the base pose: %v", tc.second, d)
		}
	}
}

func TestRefreshKeepsInnerRingAndRestoresControls(t *testing.T) {
	t.Parallel()
	r := effectLanes()
	takeEffect(t, r, wire.Effect_FASTER, wire.Target_PERSONAL)
	takeEffect(t, r, wire.Effect_REVERSE, wire.Target_GLOBAL)
	takeEffect(t, r, wire.Effect_OPEN, wire.Target_GLOBAL)
	for range 27 {
		r.Step(nil)
	}
	f := takeEffect(t, r, wire.Effect_FASTER, wire.Target_GLOBAL)
	s := f.Snakes[0]
	if !f.Open || !s.Reversed || s.Speed != .1875 || len(s.Timers) != 3 || s.Timers[0].Effect != wire.Effect_FASTER || s.Timers[0].Target != wire.Target_GLOBAL || s.Timers[0].Duration != Hz || s.Timers[0].Remaining != Hz-1 || s.Timers[1].Effect != wire.Effect_REVERSE || s.Timers[2].Effect != wire.Effect_OPEN {
		t.Fatalf("refresh duplicated or reordered the rings: %v", s)
	}
	for range Hz - 31 {
		r.Step(nil)
	}
	if s := r.Frame(true).Snakes[0]; !s.Reversed || s.Speed != .1875 || s.Timers[0].Remaining != 30 {
		t.Fatalf("old deadline removed a refreshed effect: %v", s)
	}
	r.Step(nil)
	r.Step(nil)
	f = r.Frame(true)
	for _, head := range f.Snakes {
		if f.Open || head.Reversed || head.Speed != .1875 || len(head.Timers) != 1 || head.Timers[0].Effect != wire.Effect_FASTER {
			t.Fatalf("unrelated expiry changed the refreshed speed: %v", head)
		}
	}
	for range 28 {
		r.Step(nil)
	}
	for _, head := range r.Frame(true).Snakes {
		if head.Speed != .125 || len(head.Timers) != 0 {
			t.Fatalf("speed remained after refresh expired: %v", head)
		}
	}
}

func TestGapPickupRestoresDistanceBetweenOpenings(t *testing.T) {
	t.Parallel()
	r := effectLanes()
	takeEffect(t, r, wire.Effect_GAPS, wire.Target_PERSONAL)
	for range 3*Hz - 1 {
		r.Step(nil)
	}
	var ends []float32
	var last float32
	for _, line := range r.Frame(true).Trails {
		if line.Color != 1 {
			continue
		}
		if last != 0 && line.X-last > .01 {
			ends = append(ends, last)
		}
		last = line.EndX
	}
	if len(ends) < 4 || math.Abs(float64(ends[1]-ends[0])-.05) > .00001 || math.Abs(float64(ends[3]-ends[2])-.1) > .00001 {
		t.Fatalf("expected 5 then 10 diameters between openings: %v", ends)
	}
}
