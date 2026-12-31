package game_test

import (
	"math"
	"slices"
	"testing"

	"github.com/wiktor-jedski/achtung/internal/game"
	"github.com/wiktor-jedski/achtung/internal/rules"
	"github.com/wiktor-jedski/achtung/internal/wire"
	"google.golang.org/protobuf/proto"
)

var pair = []game.Entrant{{ID: 17, Color: 3}, {ID: 42, Color: 5}}

// Positions and rates cross the wire as float32.
const tolerance = 1e-6

func TestReplayDeterministicMovementWarmupWrap(t *testing.T) {
	t.Parallel()
	s := rules.Defaults()
	s.Values["warmup"], s.Values["crossing"] = 10, 4
	s.Values["firstSpawn"] = 0
	a, b := game.New(s, 23, pair), game.New(s, 23, pair)
	start := a.Frame(true)
	if start.Tick != 0 || !start.Replace || len(start.Snakes) != 2 || !proto.Equal(start, b.Frame(true)) {
		t.Fatal("same seed did not reproduce both initial poses")
	}
	// One straight path travels 2.5 field widths, enough to guarantee a wrap
	// at any heading. The other turns a full circle every two seconds.
	straight, turning := start.Snakes[0], start.Snakes[1]
	y, x := math.Sincos(float64(straight.Angle))
	for tick := uint32(1); tick <= 10*game.Hz; tick++ {
		inputs := []game.Input{{Player: turning.Player, Turn: -1, Seq: tick}}
		if a.Step(inputs).Ended || b.Step(inputs).Ended {
			t.Fatalf("elimination during warm-up at tick %d", tick)
		}
		f := a.Frame(false)
		if a.Tick() != tick || f.Tick != tick || !proto.Equal(f, b.Frame(false)) {
			t.Fatalf("seeded replays diverged at tick %d", tick)
		}
		if len(f.Snakes) != 2 || len(f.Trails) != 0 || (tick < 10*game.Hz && len(f.Pickups) != 0) {
			t.Fatalf("warm-up emitted hazards or lost heads at tick %d", tick)
		}
		seconds := float64(tick) / game.Hz
		p, q := f.Snakes[0], f.Snakes[1]
		dx := float64(p.X) - float64(straight.X) - x*seconds/4
		dy := float64(p.Y) - float64(straight.Y) - y*seconds/4
		if p.X < 0 || p.X > 1 || p.Y < 0 || p.Y > 1 || p.Speed != .25 ||
			math.Hypot(math.Remainder(dx, 1), math.Remainder(dy, 1)) > tolerance {
			t.Fatalf("tick %d: incorrect wrapped travel from %v to %v", tick, straight, p)
		}
		angle := float64(turning.Angle) - math.Pi*seconds
		if q.Ack != tick || math.Abs(float64(q.Turn)+math.Pi) > tolerance ||
			math.Abs(math.Remainder(float64(q.Angle)-angle, 2*math.Pi)) > tolerance {
			t.Fatalf("tick %d: incorrect left turn %v", tick, q)
		}
	}
}

// Select by the visible warm-up pose, not by a particular seed's trajectory.
// A quarter-field margin leaves an unobstructed straight path after departure.
func straightRun(t *testing.T, s *wire.Settings) *game.Round {
	t.Helper()
	s.Values["warmup"] = 1
	for seed := range uint64(64) {
		r := game.New(s, seed, pair)
		for range game.Hz {
			r.Step(nil)
		}
		h := r.Frame(true).Snakes[0]
		if h.X > .25 && h.X < .75 && h.Y > .25 && h.Y < .75 {
			r.Remove(pair[1].ID)
			return r
		}
	}
	t.Fatal("no interior warm-up pose")
	return nil
}

func TestReplayTravelAndRoundedGaps(t *testing.T) {
	t.Parallel()
	for _, crossing := range []float64{4, 8} {
		s := rules.Defaults()
		s.Pickups = false
		s.Values["crossing"], s.Values["diameter"], s.Values["gapInterval"] = crossing, .5, 10
		r := straightRun(t, s)
		start := r.Frame(true).Snakes[0]
		for range int(crossing * game.Hz / 5) {
			r.Step(nil)
		}
		f := r.Frame(true)
		if len(f.Snakes) != 1 || len(f.Pickups) != 0 {
			t.Fatal("unexpected elimination or pickup on straight path")
		}
		end := f.Snakes[0]
		if math.Abs(math.Hypot(float64(end.X-start.X), float64(end.Y-start.Y))-.2) > tolerance {
			t.Fatalf("%gs crossing: wrong travel from %v to %v", crossing, start, end)
		}
		// With a 0.005 diameter and two-diameter opening, cap centers must
		// be 0.015 apart. Ignore the random offset before the first gap.
		var previous *wire.Segment
		var lastGap float64
		gaps := 0
		for _, seg := range f.Trails {
			if seg.Color != pair[0].Color || math.Abs(float64(seg.Radius)-.0025) > tolerance {
				t.Fatalf("incorrect straight trail: %v", seg)
			}
			if previous != nil {
				gap := math.Hypot(float64(seg.X-previous.EndX), float64(seg.Y-previous.EndY))
				if gap > tolerance {
					clearance := gap - float64(previous.Radius+seg.Radius)
					at := math.Hypot(float64(previous.EndX-start.X), float64(previous.EndY-start.Y))
					if math.Abs(clearance-.01) > tolerance || (gaps > 0 && math.Abs(at-lastGap-.05) > tolerance) {
						t.Fatalf("%gs crossing: gap at %g, previous %g, clear width %g", crossing, at, lastGap, clearance)
					}
					lastGap = at
					gaps++
				}
			}
			previous = seg
		}
		if gaps < 3 {
			t.Fatalf("only %d complete gaps over four intervals", gaps)
		}
	}
}

func TestReplaySnapshotDoesNotConsumeDeltas(t *testing.T) {
	t.Parallel()
	s := rules.Defaults()
	s.Values["firstSpawn"] = 0
	s.Enabled = []wire.Effect{wire.Effect_SHIELD}
	r := straightRun(t, s)
	var trails []*wire.Segment
	for range 4 {
		for range game.Hz / 4 {
			r.Step(nil)
		}
		// A reconnecting player requests a snapshot before the broadcast.
		full := r.Frame(true)
		delta := r.Frame(false)
		if !full.Replace || delta.Replace || len(delta.Snakes) != 1 || full.Tick != r.Tick() {
			t.Fatalf("invalid snapshot or delta at tick %d", r.Tick())
		}
		for _, seg := range delta.Trails {
			trails = append(trails, proto.CloneOf(seg))
		}
		rebuilt := &wire.Frame{Tick: delta.Tick, Replace: true, Open: delta.Open, Snakes: delta.Snakes, Pickups: delta.Pickups, Trails: trails}
		if !proto.Equal(rebuilt, full) || len(r.Frame(false).Trails) != 0 {
			t.Fatalf("tick %d: replayed %d segments, snapshot has %d", r.Tick(), len(trails), len(full.Trails))
		}
	}
	if len(trails) == 0 {
		t.Fatal("no live trail reached the broadcast")
	}
}

func TestReplayPickupScheduleExpiryAndClearance(t *testing.T) {
	t.Parallel()
	s := rules.Defaults()
	v := s.Values
	v["firstSpawn"], v["spawnInterval"], v["lifetime"], v["pickupLimit"] = 1, 2, 5, 2
	v["crossing"] = 20
	s.Enabled = []wire.Effect{wire.Effect_OPEN}
	r := straightRun(t, s)
	// New pickups clear the head by 0.10, so it cannot collect the first
	// item before the second spawn. Remove it then to isolate expiration.
	for second, remaining := range [][]uint32{nil, {5}, {4}, {3, 5}, {2, 4}, {1, 3}, {2}, {1, 5}} {
		if second > 0 {
			for range game.Hz - 1 {
				r.Step(nil)
			}
			if second == 1 && len(r.Frame(true).Pickups) != 0 {
				t.Fatal("first spawn occurred early")
			}
			r.Step(nil)
		}
		f := r.Frame(true)
		if len(f.Pickups) != len(remaining) {
			t.Fatalf("live second %d: got %d pickups, want %d", second, len(f.Pickups), len(remaining))
		}
		for i, seconds := range remaining {
			p := f.Pickups[i]
			if p.Remaining != seconds*game.Hz || p.Effect != wire.Effect_OPEN || p.Target != wire.Target_GLOBAL {
				t.Fatalf("live second %d: expected global open with %ds left, got %v", second, seconds, p)
			}
			if seconds == 5 {
				checkClearance(t, f, p)
			}
		}
		if second == 3 {
			if len(f.Snakes) != 1 || len(f.Trails) == 0 {
				t.Fatal("missing head or trails during pickup placement")
			}
			r.Remove(pair[0].ID)
		}
	}
}

func checkClearance(t *testing.T, f *wire.Frame, p *wire.Pickup) {
	t.Helper()
	x, y, radius := float64(p.X), float64(p.Y), float64(p.Radius)
	if math.Abs(radius-.02) > tolerance || min(x, y, 1-x, 1-y)-radius < .05-tolerance {
		t.Fatalf("invalid pickup size or edge clearance: %v", p)
	}
	for _, h := range f.Snakes {
		if math.Hypot(x-float64(h.X), y-float64(h.Y))-radius-float64(h.Radius) < .1-tolerance {
			t.Fatalf("pickup too close to head %d", h.Player)
		}
	}
	for _, q := range f.Pickups {
		if q != p && math.Hypot(x-float64(q.X), y-float64(q.Y))-radius-float64(q.Radius) < .1-tolerance {
			t.Fatal("pickup too close to another pickup")
		}
	}
	for _, seg := range f.Trails {
		dx, dy := float64(seg.EndX-seg.X), float64(seg.EndY-seg.Y)
		px, py := x-float64(seg.X), y-float64(seg.Y)
		u := 0.0
		if length2 := dx*dx + dy*dy; length2 != 0 {
			u = max(0, min(1, (px*dx+py*dy)/length2))
		}
		if math.Hypot(px-u*dx, py-u*dy)-radius-float64(seg.Radius) < .02-tolerance {
			t.Fatalf("pickup too close to trail %v", seg)
		}
	}
}

func TestReplayWeightedTargetSelection(t *testing.T) {
	t.Parallel()
	s := rules.Defaults()
	s.Values["warmup"], s.Values["firstSpawn"] = 1, 0
	draw := func(seed uint64) *wire.Pickup {
		t.Helper()
		r := game.New(s, seed, pair)
		for range game.Hz {
			r.Step(nil)
		}
		f := r.Frame(true)
		if len(f.Pickups) != 1 {
			t.Fatalf("seed %d: expected immediate pickup at activation", seed)
		}
		return f.Pickups[0]
	}
	all := []wire.Target{wire.Target_PERSONAL, wire.Target_OPPONENTS, wire.Target_GLOBAL}
	for effect := wire.Effect_LARGER; effect <= wire.Effect_CLEAR; effect++ {
		targets := all
		switch effect {
		case wire.Effect_REVERSE:
			targets = all[1:]
		case wire.Effect_SHIELD:
			targets = all[:1]
		case wire.Effect_OPEN, wire.Effect_CLEAR:
			targets = all[2:]
		}
		s.Enabled = []wire.Effect{effect}
		seen := make(map[wire.Target]bool)
		for seed := range uint64(48) {
			p := draw(seed)
			if p.Effect != effect || !slices.Contains(targets, p.Target) {
				t.Fatalf("enabled only %s; illegal pickup %v", effect, p)
			}
			seen[p.Target] = true
		}
		if len(seen) != len(targets) {
			t.Fatalf("%s targets %v; want %v", effect, seen, targets)
		}
	}
	// With only these two enabled the expected share is 14/(14+8),
	// not one half or the 42/(42+8) produced by weighting each variant.
	s.Enabled = []wire.Effect{wire.Effect_FASTER, wire.Effect_SHIELD}
	fast := 0
	for seed := range uint64(512) {
		switch p := draw(seed); p.Effect {
		case wire.Effect_FASTER:
			fast++
		case wire.Effect_SHIELD:
		default:
			t.Fatalf("disabled effect selected: %v", p)
		}
	}
	if fast < 285 || fast > 367 {
		t.Fatalf("FASTER drawn %d/512 times; want about 326 at weights 14:8", fast)
	}
}

func TestReplayEndResultAndDeadTrails(t *testing.T) {
	t.Parallel()
	s := rules.Defaults()
	s.Pickups = false
	s.Values["warmup"], s.Values["crossing"] = 1, 4
	// A straight head must reach a closed border within a field diagonal.
	for seed := range uint64(16) {
		r := game.New(s, seed, pair)
		var first game.Result
		var deadTrail *wire.Segment
		for range 7 * game.Hz {
			result := r.Step(nil)
			if first.Ended {
				if result != first {
					t.Fatalf("seed %d: later death changed %+v to %+v", seed, first, result)
				}
				continue
			}
			a, b := r.Alive(pair[0].ID), r.Alive(pair[1].ID)
			if result.Ended != (!a || !b) {
				t.Fatalf("seed %d tick %d: wrong settlement time", seed, r.Tick())
			}
			if !result.Ended {
				continue
			}
			first = result
			if !a && !b {
				break // A same-step finish has no surviving pose to check.
			}
			winner, loser := pair[0], pair[1]
			if b {
				winner, loser = loser, winner
			}
			f := r.Frame(true)
			if first.Winner != winner.ID || len(f.Snakes) != 1 || f.Snakes[0].Player != winner.ID {
				t.Fatalf("survivor %d, result %+v, live heads %v", winner.ID, first, f.Snakes)
			}
			for _, seg := range f.Trails {
				if seg.Color == loser.Color {
					deadTrail = proto.CloneOf(seg)
					break
				}
			}
		}
		f := r.Frame(true)
		if !first.Ended || len(f.Snakes) != 0 || r.Alive(pair[0].ID) || r.Alive(pair[1].ID) {
			t.Fatalf("seed %d: round never finished, result %+v, heads %v", seed, first, f.Snakes)
		}
		if deadTrail != nil {
			if !slices.ContainsFunc(f.Trails, func(seg *wire.Segment) bool { return proto.Equal(seg, deadTrail) }) {
				t.Fatalf("seed %d: the loser's trail disappeared after the winner died", seed)
			}
			return
		}
	}
	t.Fatal("no round preserved both a winner and dead players' trails")
}

func TestReplayComputersAvoidClosedWallsWithoutControls(t *testing.T) {
	t.Parallel()
	s := rules.Defaults()
	s.Pickups = false
	s.Values["warmup"], s.Values["crossing"] = 1, 4
	players := []game.Entrant{{ID: 17, Color: 3, Computer: true}, {ID: 42, Color: 5, Computer: true}}
	forged := []game.Input{{Player: 17, Turn: 1, Seq: 9}, {Player: 42, Turn: -1, Seq: 8}}
	// Allow for unlucky starts. Six live seconds exceed a field diagonal;
	// neither head can survive by coasting from its warm-up pose.
	for seed := range uint64(16) {
		a, b := game.New(s, seed, players), game.New(s, seed, players)
		for range 7 * game.Hz {
			if a.Step(nil) != b.Step(forged) {
				t.Fatalf("seed %d: client input changed the outcome", seed)
			}
		}
		if !proto.Equal(a.Frame(true), b.Frame(true)) {
			t.Fatalf("seed %d: client input changed computer paths", seed)
		}
		if a.Alive(17) && a.Alive(42) {
			return
		}
	}
	t.Fatal("no pair of computers steered clear of the walls and trails")
}

func BenchmarkRound(b *testing.B) {
	s := rules.Defaults()
	var players [8]game.Entrant
	var inputs [8]game.Input
	for i := range players {
		id := uint32(i + 1)
		players[i] = game.Entrant{ID: id, Color: id}
		inputs[i] = game.Input{Player: id, Turn: i%3 - 1}
	}
	seed := uint64(1)
	r := game.New(s, seed, players[:])
	for range uint32(s.Values["warmup"]) * game.Hz {
		r.Step(nil)
	}
	var restart uint32
	b.ReportAllocs()
	for b.Loop() {
		for range game.Hz / 60 {
			if r.Step(inputs[:]).Ended && restart == 0 {
				restart = r.Tick() + 3*game.Hz
			}
			if r.Tick() == restart {
				seed++
				r = game.New(s, seed, players[:])
				restart = 0
			}
		}
		r.Frame(false)
	}
}
