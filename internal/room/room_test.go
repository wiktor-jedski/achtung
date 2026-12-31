package room_test

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/wiktor-jedski/achtung/internal/game"
	"github.com/wiktor-jedski/achtung/internal/room"
	"github.com/wiktor-jedski/achtung/internal/rules"
	"github.com/wiktor-jedski/achtung/internal/wire"
	"google.golang.org/protobuf/proto"
)

const code = "a2bc34"

type table struct {
	*room.Room
	t   *testing.T
	now time.Time
	seq uint32
}

func newTable(t *testing.T) *table {
	now := time.Unix(100, 0)
	return &table{Room: room.New(code, 42, now), t: t, now: now}
}

func (g *table) move(d time.Duration) {
	g.now = g.now.Add(d)
	g.Poll(g.now)
}

func (g *table) admit(mode wire.Mode) *wire.Welcome {
	g.t.Helper()
	cmd := &wire.Command{Action: wire.Action_JOIN, Mode: mode, Code: code}
	if g.Revision() == 0 {
		cmd.Action, cmd.Code = wire.Action_CREATE, ""
	}
	w, err := g.Admit(cmd, g.now)
	if err != nil {
		g.t.Fatal(err)
	}
	return w
}

func (g *table) send(id uint32, c *wire.Command) {
	g.t.Helper()
	g.seq++
	c.Seq = g.seq
	if err := g.Command(id, c, g.now); err != nil {
		g.t.Fatalf("%s: %v", c.Action, err)
	}
}

func (g *table) reject(id uint32, c *wire.Command) {
	g.t.Helper()
	before := proto.Clone(g.State())
	rev := g.Revision()
	if err := g.Command(id, c, g.now); err == nil {
		g.t.Fatalf("accepted invalid %s", c.Action)
	}
	if !proto.Equal(g.State(), before) || rev != g.Revision() {
		g.t.Fatalf("rejected %s changed public state", c.Action)
	}
}

func (g *table) act(id uint32, a wire.Action) { g.t.Helper(); g.send(id, &wire.Command{Action: a}) }
func (g *table) steer(device, player uint32, left, right bool) {
	g.t.Helper()
	g.send(device, &wire.Command{Action: wire.Action_STEER, Player: player, Left: left, Right: right})
}

func TestOwnersSetUpPlayersAndHostStartsWithNewSettings(t *testing.T) {
	t.Parallel()
	g := newTable(t)
	host := g.admit(wire.Mode_KEYBOARD).Device
	keyboard := g.admit(wire.Mode_KEYBOARD).Device
	touch := g.admit(wire.Mode_TOUCH)
	phone := touch.Device
	g.act(keyboard, wire.Action_ADD)
	first := g.State().Players[0]
	if first.Name != "Player 1" || first.Color == 0 || first.LeftKey != "" || first.RightKey != "" {
		t.Fatal("expected an automatic identity with unassigned keys")
	}
	g.reject(phone, &wire.Command{Action: wire.Action_ADD, Name: "pLaYeR 1"})
	g.reject(phone, &wire.Command{Action: wire.Action_ADD, Color: first.Color})
	g.send(phone, &wire.Command{Action: wire.Action_ADD, Name: "Fly"})
	g.reject(phone, &wire.Command{Action: wire.Action_ADD})
	g.reject(phone, &wire.Command{Action: wire.Action_STEER, Player: first.Id, Left: true, Right: true})
	g.reject(phone, &wire.Command{Action: wire.Action_REMOVE, Player: first.Id})
	g.reject(host, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, Name: "New"})
	g.reject(phone, &wire.Command{Action: wire.Action_EDIT, Player: g.State().Players[1].Id, LeftKey: "KeyA"})
	before := proto.Clone(g.State())
	g.steer(keyboard, first.Id, true, true)
	if !proto.Equal(before, g.State()) {
		t.Fatal("steering changed the lobby roster")
	}
	g.reject(host, &wire.Command{Action: wire.Action_START})
	g.send(keyboard, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, LeftKey: "KeyQ", RightKey: "KeyW"})
	g.Disconnect(phone, g.now)
	g.reject(host, &wire.Command{Action: wire.Action_START})
	if _, err := g.recover(touch); err != nil {
		t.Fatal(err)
	}
	settings := rules.Defaults()
	configure := &wire.Command{Action: wire.Action_CONFIGURE, Settings: settings}
	g.reject(phone, configure)
	settings.Values["turn"] = 91
	g.reject(host, configure)
	settings.Values["turn"] = 360
	g.send(host, configure)
	settings.Values["turn"] = 90
	if g.State().Settings.Values["turn"] != 360 {
		t.Fatal("settings changed without approval")
	}
	g.reject(keyboard, &wire.Command{Action: wire.Action_START})
	g.act(host, wire.Action_START)
	g.reject(host, configure)
	if g.State().Phase != wire.Phase_WARMUP || len(g.Frame(true).Snakes) != 2 {
		t.Fatal("complete roster did not start with the new settings")
	}
}

func TestComputerPlayersBelongToTheRoom(t *testing.T) {
	t.Parallel()
	g := newTable(t)
	host := g.admit(wire.Mode_TOUCH).Device
	guest := g.admit(wire.Mode_KEYBOARD).Device
	g.send(host, &wire.Command{Action: wire.Action_ADD, Name: "computer 1"})
	g.reject(guest, &wire.Command{Action: wire.Action_ADD_COMPUTER})
	g.act(host, wire.Action_ADD_COMPUTER)
	human, computer := g.State().Players[0], g.State().Players[1]
	if computer.Device != 0 || computer.Name != "Computer 2" || computer.Color == human.Color {
		t.Fatal("computer did not get a distinct identity without a device")
	}
	edit := &wire.Command{Action: wire.Action_EDIT, Player: computer.Id, Name: "Rivet", Color: 6}
	g.reject(guest, edit)
	g.reject(guest, &wire.Command{Action: wire.Action_REMOVE, Player: computer.Id})
	g.reject(host, &wire.Command{Action: wire.Action_EDIT, Player: computer.Id, Color: human.Color})
	g.send(host, &wire.Command{Action: wire.Action_TRANSFER, Device: guest})
	g.reject(host, edit)
	g.send(guest, edit)
	g.reject(guest, &wire.Command{Action: wire.Action_EDIT, Player: computer.Id, LeftKey: "KeyA"})
	g.reject(guest, &wire.Command{Action: wire.Action_ADD_COMPUTER, RightKey: "KeyD"})
	g.act(guest, wire.Action_START)
	g.reject(guest, &wire.Command{Action: wire.Action_ADD_COMPUTER})
	g.reject(guest, &wire.Command{Action: wire.Action_EDIT, Player: computer.Id, Name: "Swap"})
	g.reject(guest, &wire.Command{Action: wire.Action_STEER, Player: computer.Id, Left: true})
	g.act(guest, wire.Action_RESTART)
	g.act(guest, wire.Action_LEAVE)
	if g.State().Host != host || !computer.Alive || computer.Name != "Rivet" || computer.Color != 6 {
		t.Fatal("computer lost its identity or left with the host")
	}
	g.act(host, wire.Action_PAUSE)
	g.act(host, wire.Action_RESET)
	g.act(host, wire.Action_START)
	g.send(host, &wire.Command{Action: wire.Action_REMOVE, Player: computer.Id})
	if len(g.State().Players) != 1 || g.State().Winner != human.Id || human.Score != 1 {
		t.Fatal("removing the computer did not award the last player the round")
	}
}

func TestComputerPlayersLeaveSpaceForAHuman(t *testing.T) {
	t.Parallel()
	g := newTable(t)
	host := g.admit(wire.Mode_KEYBOARD).Device
	for range 7 {
		g.act(host, wire.Action_ADD_COMPUTER)
	}
	g.reject(host, &wire.Command{Action: wire.Action_ADD_COMPUTER})
	g.reject(host, &wire.Command{Action: wire.Action_START})
	g.act(host, wire.Action_ADD)
	g.reject(host, &wire.Command{Action: wire.Action_START})
	g.send(host, &wire.Command{Action: wire.Action_EDIT, Player: g.State().Players[7].Id, LeftKey: "KeyA", RightKey: "KeyD"})
	g.reject(host, &wire.Command{Action: wire.Action_ADD_COMPUTER})
	g.act(host, wire.Action_START)
	if len(g.Frame(true).Snakes) != 8 || len(g.State().Devices) != 1 {
		t.Fatal("seven computers and one keyboard player did not share the arena")
	}
	for range 8 * game.Hz {
		g.Step()
		for _, snake := range g.Frame(false).Snakes {
			if snake.Player != g.State().Players[7].Id && snake.Turn != 0 {
				return
			}
		}
	}
	t.Fatal("all seven computers went straight without steering")
}

func TestComputersWaitForAConnectedHumanBetweenRounds(t *testing.T) {
	t.Parallel()
	g := newTable(t)
	host := g.admit(wire.Mode_TOUCH)
	settings := rules.Defaults()
	settings.Pickups = false
	g.send(host.Device, &wire.Command{Action: wire.Action_CONFIGURE, Settings: settings})
	g.act(host.Device, wire.Action_ADD)
	g.act(host.Device, wire.Action_ADD_COMPUTER)
	g.act(host.Device, wire.Action_ADD_COMPUTER)
	g.act(host.Device, wire.Action_START)
	g.Disconnect(host.Device, g.now)
	for range 90 * game.Hz {
		if !g.Running() || g.State().Round > 1 {
			break
		}
		g.Step()
	}
	if g.State().Phase != wire.Phase_WAITING || g.State().Round != 1 {
		t.Fatal("computers did not finish their round and wait for a human")
	}
	if _, err := g.recover(host); err != nil {
		t.Fatal(err)
	}
	if g.State().Round != 2 || len(g.Frame(true).Snakes) != 3 {
		t.Fatal("the human could not rejoin both computers")
	}
}

func TestStartRequiresEverySlotToHaveControls(t *testing.T) {
	t.Parallel()
	g := newTable(t)
	host := g.admit(wire.Mode_KEYBOARD).Device
	remote := g.admit(wire.Mode_KEYBOARD).Device
	g.send(host, &wire.Command{Action: wire.Action_ADD, LeftKey: "KeyA", RightKey: "KeyS"})
	g.send(host, &wire.Command{Action: wire.Action_ADD, LeftKey: "KeyQ", RightKey: "KeyW"})
	g.act(host, wire.Action_ADD)
	local := g.State().Players[2].Id
	g.send(host, &wire.Command{Action: wire.Action_EDIT, Player: local, RightKey: "Comma"})
	g.reject(host, &wire.Command{Action: wire.Action_START})
	g.send(host, &wire.Command{Action: wire.Action_EDIT, Player: local, LeftKey: "Period"})
	g.send(remote, &wire.Command{Action: wire.Action_ADD, LeftKey: "KeyA"})
	g.reject(host, &wire.Command{Action: wire.Action_START})
	g.Disconnect(remote, g.now)
	g.reject(host, &wire.Command{Action: wire.Action_START})
	g.move(30 * time.Second)
	g.act(host, wire.Action_START)
	if len(g.Frame(true).Snakes) != 3 {
		t.Fatal("complete local players did not all enter")
	}
}

func TestAllMatchSettingsMustBeLegalTogether(t *testing.T) {
	t.Parallel()
	g := newTable(t)
	host := g.admit(wire.Mode_TOUCH)
	configure := func(s *wire.Settings) *wire.Command { return &wire.Command{Action: wire.Action_CONFIGURE, Settings: s} }
	// Endpoints and step sizes come from REQ-012, not the advertised metadata.
	bounds := map[string][3]float64{
		"target": {1, 100, 1}, "lead": {1, 10, 1}, "crossing": {4, 20, 1}, "turn": {90, 360, 15},
		"diameter": {0.5, 2, 0.25}, "gapWidth": {1, 5, 0.5}, "gapInterval": {10, 100, 5},
		"warmup": {1, 10, 1}, "firstSpawn": {0, 15, 1}, "spawnInterval": {1, 15, 1},
		"pickupLimit": {1, 20, 1}, "lifetime": {5, 60, 5},
		"largerFactor": {1.25, 3, 0.25}, "smallerFactor": {0.25, 0.75, 0.25},
		"fasterFactor": {1.25, 3, 0.25}, "slowerFactor": {0.25, 0.75, 0.25}, "gapsFactor": {1.5, 5, 0.5},
	}
	for _, key := range []string{"larger", "smaller", "reverse", "shield", "open", "faster", "slower", "gaps"} {
		bounds[key+"Seconds"] = [3]float64{1, 30, 1}
	}
	for key, b := range bounds {
		lo, hi, step := b[0], b[1], b[2]
		settings := rules.Defaults()
		for _, value := range []float64{lo, lo + step, hi} {
			settings.Values[key] = value
			g.send(host.Device, configure(settings))
			if g.State().Settings.Values[key] != value {
				t.Fatalf("%s not applied at %g", key, value)
			}
		}
		for _, value := range []float64{lo - step, lo + step/2, hi + step, math.NaN(), math.Inf(1)} {
			settings.Values[key] = value
			g.reject(host.Device, configure(settings))
		}
	}
	incomplete := rules.Defaults()
	delete(incomplete.Values, "turn")
	g.reject(host.Device, configure(incomplete))
	invalid := rules.Defaults()
	for _, effects := range [][]wire.Effect{{wire.Effect_OPEN, wire.Effect_OPEN}, {wire.Effect_NONE}, {wire.Effect(10)}} {
		invalid.Enabled = effects
		g.reject(host.Device, configure(invalid))
	}
	// A shortest interval of five equals the opening plus largest width.
	s := rules.Defaults()
	s.Values["gapInterval"], s.Values["gapWidth"], s.Values["largerFactor"] = 10, 2, 3
	g.reject(host.Device, configure(s))
	s.Values["gapsFactor"] = 2.5
	g.reject(host.Device, configure(s))
	s.Enabled = []wire.Effect{wire.Effect_GAPS}
	g.send(host.Device, configure(s))
	if len(g.State().Settings.Enabled) != 1 {
		t.Fatal("disabled size effect still constrained the gap interval")
	}
}

func TestExplicitDepartureEliminatesAllLocalEntrants(t *testing.T) {
	t.Parallel()
	g := newTable(t)
	keyboard := g.admit(wire.Mode_KEYBOARD)
	phone := g.admit(wire.Mode_TOUCH)
	g.send(keyboard.Device, &wire.Command{Action: wire.Action_ADD, LeftKey: "KeyA", RightKey: "KeyS"})
	g.send(phone.Device, &wire.Command{Action: wire.Action_ADD})
	g.send(keyboard.Device, &wire.Command{Action: wire.Action_ADD, LeftKey: "Comma", RightKey: "Period"})
	g.act(keyboard.Device, wire.Action_START)
	remaining := g.State().Players[1].Id
	g.ticks(3 * game.Hz)
	g.act(keyboard.Device, wire.Action_LEAVE)
	g.Step()
	if g.State().Host != phone.Device || len(g.State().Players) != 1 || g.State().Winner != remaining || g.State().Players[0].Score != 1 {
		t.Fatal("departure did not award the sole remaining player")
	}
	if _, err := g.recover(keyboard); err == nil {
		t.Fatal("explicit departure retained recovery rights")
	}
}

func TestLastDeviceDepartureCannotAwardAPointBetweenSlots(t *testing.T) {
	t.Parallel()
	g := newTable(t)
	keyboard := g.admit(wire.Mode_KEYBOARD)
	g.send(keyboard.Device, &wire.Command{Action: wire.Action_ADD, LeftKey: "KeyA", RightKey: "KeyS"})
	g.send(keyboard.Device, &wire.Command{Action: wire.Action_ADD, LeftKey: "Comma", RightKey: "Period"})
	g.act(keyboard.Device, wire.Action_START)
	g.act(keyboard.Device, wire.Action_LEAVE)
	g.Step()
	if g.State().Phase != wire.Phase_RESULT || g.State().Winner != 0 || len(g.State().Players) != 0 {
		t.Fatal("removing all entrants in one action did not yield a draw")
	}
}

func TestOnlyLiveSessionsCanSteer(t *testing.T) {
	t.Parallel()
	g, a, _ := playing(t, 10, 1)
	slot := g.State().Players[0].Id
	g.steer(a.Device, slot, true, false)
	g.Step()
	if g.Frame(true).Snakes[0].Turn >= 0 {
		t.Fatal("left hold did not steer")
	}
	g.Disconnect(a.Device, g.now)
	bad := &wire.Command{Action: wire.Action_STEER, Player: slot, Right: true}
	g.reject(a.Device, bad)
	g.Step()
	if g.Frame(true).Snakes[0].Turn != 0 {
		t.Fatal("lost input kept steering")
	}
	g.move(29 * time.Second)
	recovered, err := g.recover(a)
	if err != nil {
		t.Fatal(err)
	}
	g.steer(recovered.Device, slot, false, true)
	g.Step()
	if g.Frame(true).Snakes[0].Turn <= 0 {
		t.Fatal("recovery did not restore live controls")
	}
	g.Disconnect(a.Device, g.now)
	g.move(30 * time.Second)
	g.reject(a.Device, bad)
	g.Step()
	if g.Frame(true).Snakes[0].Turn != 0 {
		t.Fatal("expired device changed a heading")
	}
}

func TestCreateAndJoinRequireAnExplicitDeviceMode(t *testing.T) {
	t.Parallel()
	g := newTable(t)
	for _, mode := range []wire.Mode{0, 3} {
		if _, err := g.Admit(&wire.Command{Action: wire.Action_CREATE, Mode: mode}, g.now); err == nil {
			t.Fatalf("created a room with mode %d", mode)
		}
	}
	g.admit(wire.Mode_KEYBOARD)
	for _, mode := range []wire.Mode{0, 3} {
		if _, err := g.Admit(&wire.Command{Action: wire.Action_JOIN, Code: code, Mode: mode}, g.now); err == nil {
			t.Fatalf("joined with mode %d", mode)
		}
	}
}

func TestDeviceLimitsAndSessionRevocation(t *testing.T) {
	t.Parallel()
	g := newTable(t)
	if _, err := g.Admit(&wire.Command{Action: wire.Action_CREATE, Code: code, Mode: wire.Mode_KEYBOARD}, g.now); err == nil {
		t.Fatal("creator assigned a room code")
	}
	host := g.admit(wire.Mode_KEYBOARD)
	phone := g.admit(wire.Mode_TOUCH)
	for range 6 {
		g.admit(wire.Mode_KEYBOARD)
	}
	g.Disconnect(phone.Device, g.now)
	for _, mode := range []wire.Mode{wire.Mode_KEYBOARD, wire.Mode_TOUCH} {
		if _, err := g.Admit(&wire.Command{Action: wire.Action_JOIN, Code: code, Mode: mode}, g.now); err == nil {
			t.Fatalf("admitted excess %s", mode)
		}
	}
	if _, err := g.recover(phone); err != nil {
		t.Fatal(err)
	}
	g.send(phone.Device, &wire.Command{Action: wire.Action_ADD})
	g.send(host.Device, &wire.Command{Action: wire.Action_REMOVE, Device: phone.Device})
	if len(g.State().Players) != 0 {
		t.Fatal("kick retained the device's players")
	}
	if _, err := g.recover(phone); err == nil {
		t.Fatal("kicked session could still recover")
	}
	replacement := g.admit(wire.Mode_TOUCH)
	g.act(replacement.Device, wire.Action_LEAVE)
	if _, err := g.recover(replacement); err == nil {
		t.Fatal("leave failed to revoke token")
	}
	g.act(host.Device, wire.Action_CLOSE)
	if _, err := g.recover(host); err == nil || g.Closed() == "" {
		t.Fatal("host closure allowed recovery")
	}
}

func (g *table) recover(w *wire.Welcome) (*wire.Welcome, error) {
	return g.Admit(&wire.Command{Action: wire.Action_RECOVER, Code: code, Token: w.Token}, g.now)
}

func TestHostReservationMigrationAndTransfer(t *testing.T) {
	t.Parallel()
	g := newTable(t)
	host := g.admit(wire.Mode_KEYBOARD)
	first := g.admit(wire.Mode_TOUCH)
	g.move(time.Second)
	unassigned := g.admit(wire.Mode_KEYBOARD)
	g.move(time.Second)
	second := g.admit(wire.Mode_TOUCH)
	g.Disconnect(first.Device, g.now)
	if _, err := g.recover(first); err != nil {
		t.Fatal(err)
	}
	for _, d := range []*wire.Welcome{first, second} {
		g.send(d.Device, &wire.Command{Action: wire.Action_ADD})
	}
	for i := range 2 {
		g.send(host.Device, &wire.Command{Action: wire.Action_ADD, LeftKey: fmt.Sprintf("Digit%d", 2*i), RightKey: fmt.Sprintf("Digit%d", 2*i+1)})
	}
	before := proto.Clone(g.State())
	g.Disconnect(host.Device, g.now)
	g.move(29 * time.Second)
	g.reject(first.Device, &wire.Command{Action: wire.Action_CLOSE})
	recovered, err := g.recover(host)
	if err != nil || recovered.Device != host.Device || !proto.Equal(before, g.State()) {
		t.Fatal("recovery lost host rights or local slots")
	}
	g.Disconnect(host.Device, g.now)
	g.now = g.now.Add(30 * time.Second)
	if _, err := g.recover(recovered); err == nil {
		t.Fatal("accepted a token at expiry")
	}
	if g.State().Host != unassigned.Device || len(g.State().Players) != 2 {
		t.Fatal("host did not move to the longest-connected device")
	}
	g.send(unassigned.Device, &wire.Command{Action: wire.Action_TRANSFER, Device: second.Device})
	g.reject(unassigned.Device, &wire.Command{Action: wire.Action_CLOSE})
	g.act(unassigned.Device, wire.Action_LEAVE)
	if g.State().Host != second.Device {
		t.Fatal("the previous host's departure undid the transfer")
	}
	g.act(second.Device, wire.Action_LEAVE)
	if g.State().Host != first.Device {
		t.Fatal("remaining device did not inherit host rights")
	}
}

func TestKeyboardBindingsAreLocalAndIndependent(t *testing.T) {
	t.Parallel()
	g := newTable(t)
	a, b := g.admit(wire.Mode_KEYBOARD).Device, g.admit(wire.Mode_KEYBOARD).Device
	add := &wire.Command{Action: wire.Action_ADD, LeftKey: "ArrowLeft", RightKey: "ArrowRight"}
	g.send(a, add)
	g.reject(a, add)
	g.send(b, add)
	g.reject(a, &wire.Command{Action: wire.Action_ADD, LeftKey: "Escape", RightKey: "KeyK"})
	g.send(a, &wire.Command{Action: wire.Action_ADD, LeftKey: "ShiftLeft", RightKey: "Semicolon"})
	first, other := g.State().Players[0], g.State().Players[2]
	edit := &wire.Command{Action: wire.Action_EDIT, Player: first.Id, Name: "Fly", Color: 7, LeftKey: "KeyA", RightKey: "ShiftLeft"}
	g.reject(a, edit)
	edit.RightKey = "KeyD"
	g.send(a, edit)
	first, other = g.State().Players[0], g.State().Players[2]
	if first.LeftKey != "KeyA" || first.RightKey != "KeyD" || other.RightKey != "Semicolon" || other.LeftKey != "ShiftLeft" {
		t.Fatal("rebinding changed the wrong keys")
	}
	g.reject(a, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, Name: "New", RightKey: "KeyA"})
	g.reject(a, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, Color: 5, LeftKey: "Semicolon"})
	g.reject(a, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, LeftKey: "Escape"})
	g.reject(a, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, RightKey: "Unidentified"})
	g.reject(a, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, Name: "New", Color: other.Color})
	g.reject(a, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, Name: other.Name, Color: 5})
	g.reject(a, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, Name: " ", LeftKey: "KeyQ"})
	g.reject(a, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, Color: 9, RightKey: "KeyQ"})
	patch := &wire.Command{Action: wire.Action_EDIT, Player: first.Id, LeftKey: "KeyQ"}
	g.send(a, patch)
	if patch.Name != "" || patch.Color != 0 || patch.RightKey != "" {
		t.Fatal("edit filled in omitted command fields")
	}
	g.send(a, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, RightKey: "KeyW"})
	first = g.State().Players[0]
	if first.Name != "Fly" || first.Color != 7 || first.LeftKey != "KeyQ" || first.RightKey != "KeyW" {
		t.Fatal("single-key edits replaced other fields")
	}
	g.send(a, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, Name: " Sky "})
	g.send(a, &wire.Command{Action: wire.Action_EDIT, Player: first.Id, Color: 5})
	first = g.State().Players[0]
	if first.Name != "Sky" || first.Color != 5 || first.LeftKey != "KeyQ" || first.RightKey != "KeyW" {
		t.Fatal("identity edits changed the controls or each other")
	}
	for i := range 5 {
		g.send(a, &wire.Command{Action: wire.Action_ADD, LeftKey: fmt.Sprintf("Digit%d", i), RightKey: fmt.Sprintf("Numpad%d", i)})
	}
	g.reject(a, &wire.Command{Action: wire.Action_ADD, LeftKey: "Comma", RightKey: "Period"})
	g.send(b, &wire.Command{Action: wire.Action_REMOVE, Player: g.State().Players[1].Id})
	g.send(a, &wire.Command{Action: wire.Action_ADD, LeftKey: "Comma", RightKey: "Period"})
	if len(g.State().Players) != 8 {
		t.Fatal("removed player did not release a slot")
	}
}

func playing(t *testing.T, target, lead float64) (*table, *wire.Welcome, *wire.Welcome) {
	t.Helper()
	g := newTable(t)
	a, b := g.admit(wire.Mode_TOUCH), g.admit(wire.Mode_TOUCH)
	settings := rules.Defaults()
	settings.Pickups = false
	settings.Values["target"], settings.Values["lead"] = target, lead
	settings.Values["warmup"] = 1
	g.send(a.Device, &wire.Command{Action: wire.Action_CONFIGURE, Settings: settings})
	for _, w := range []*wire.Welcome{a, b} {
		g.send(w.Device, &wire.Command{Action: wire.Action_ADD})
	}
	g.act(a.Device, wire.Action_START)
	return g, a, b
}

func (g *table) ticks(n int) {
	for range n {
		g.Step()
	}
}

func (g *table) result() {
	g.t.Helper()
	// Without pickups, straight paths reach a closed border in under 12 s.
	for range 15 * game.Hz {
		if g.State().Phase == wire.Phase_RESULT {
			return
		}
		g.Step()
	}
	g.t.Fatalf("no result, phase %s", g.State().Phase)
}

func TestCountdownFreezesPlayButNotSessionClocks(t *testing.T) {
	t.Parallel()
	g, a, b := playing(t, 10, 1)
	host := g.State().Host
	first := g.State().Players[0].Id
	g.steer(a.Device, first, true, false)
	g.steer(a.Device, first, false, false)
	g.steer(a.Device, first, false, true)
	g.steer(a.Device, first, false, false)
	g.Step()
	if g.Frame(true).Snakes[0].Turn <= 0 {
		t.Fatal("latest short tap did not turn right")
	}
	g.Step()
	if g.Frame(true).Snakes[0].Turn != 0 {
		t.Fatal("tap lasted more than one step")
	}
	g.steer(a.Device, first, true, false)
	g.act(host, wire.Action_PAUSE)
	frozen := proto.Clone(g.Frame(true))
	g.Disconnect(b.Device, g.now)
	g.move(30 * time.Second)
	if _, err := g.recover(b); err == nil {
		t.Fatal("pause extended recovery")
	}
	g.act(host, wire.Action_RESUME)
	for i := uint32(3); i > 0; i-- {
		g.ticks(game.Hz)
		if g.State().ResumeSeconds != i || g.Running() || !g.State().Paused || !proto.Equal(g.Frame(true), frozen) {
			t.Fatalf("simulation advanced during countdown at %d", i)
		}
		if i == 1 {
			g.steer(a.Device, first, false, true)
		}
		g.move(time.Second)
	}
	if !g.Running() || g.State().Paused || g.State().Seconds != 1 {
		t.Fatal("resume did not restore warm-up")
	}
	g.Step()
	if g.Frame(true).Snakes[0].Turn <= 0 {
		t.Fatal("hold during countdown ignored")
	}
	g.ticks(game.Hz - 3)
	if g.State().Phase != wire.Phase_LIVE {
		t.Fatal("warm-up did not use executed ticks")
	}
}

func TestReleaseAfterEliminationDoesNotSteerNextRound(t *testing.T) {
	t.Parallel()
	g, _, _ := playing(t, 10, 1)
	for _, p := range g.State().Players {
		g.steer(p.Device, p.Id, true, false)
	}
	g.result()
	for _, p := range g.State().Players {
		g.steer(p.Device, p.Id, false, false)
	}
	g.ticks(3*game.Hz + 1)
	frame := g.Frame(true)
	if frame.Round != 2 || len(frame.Snakes) != 2 || frame.Snakes[0].Turn != 0 || frame.Snakes[1].Turn != 0 {
		t.Fatal("released keys still turned a head after respawn")
	}
}
func TestExpiredSurvivorCanWinMatch(t *testing.T) {
	t.Parallel()
	g, a, b := playing(t, 1, 1)
	g.ticks(game.Hz)
	g.Disconnect(a.Device, g.now)
	g.Disconnect(b.Device, g.now)
	g.move(30 * time.Second)
	if !g.Running() || len(g.Frame(true).Snakes) != 2 {
		t.Fatal("link loss eliminated a live entrant")
	}
	g.result()
	winner := g.State().Winner
	if winner == 0 || g.State().Seconds != 3 {
		t.Fatal("expected a sole survivor and result countdown")
	}
	g.ticks(3*game.Hz - 1)
	if g.State().Phase != wire.Phase_RESULT || g.State().Seconds != 1 {
		t.Fatal("result play ended early")
	}
	g.Step()
	if g.Running() || g.State().Phase != wire.Phase_FINAL || g.State().Winner != winner {
		t.Fatal("expired survivor lost match victory")
	}
	points := uint32(0)
	for _, p := range g.State().Players {
		if p.Id == winner {
			points = p.Score
		}
	}
	if points != 1 {
		t.Fatalf("settled survivor received %d points", points)
	}
	host := g.admit(wire.Mode_KEYBOARD)
	g.act(host.Device, wire.Action_RESET)
	if len(g.State().Players) != 0 || g.State().Phase != wire.Phase_LOBBY {
		t.Fatal("expired entrants retained slots after reset")
	}
}

func TestLateEntryAndEligibilityAcrossRounds(t *testing.T) {
	t.Parallel()
	g, a, _ := playing(t, 10, 1)
	g.Disconnect(a.Device, g.now)
	late := g.admit(wire.Mode_TOUCH)
	g.send(late.Device, &wire.Command{Action: wire.Action_ADD})
	if !g.State().Players[2].Pending || len(g.Frame(true).Snakes) != 2 {
		t.Fatal("late player entered a running round")
	}
	g.result()
	g.ticks(3 * game.Hz)
	f := g.Frame(false)
	if f.Round != 2 || !f.Replace || len(f.Snakes) != 3 || g.State().Players[2].Pending {
		t.Fatal("reserved or late entrant not admitted on round two")
	}
	points := uint32(0)
	for _, p := range g.State().Players {
		points += p.Score
	}
	if points != 1 || g.State().Players[2].Score != 0 {
		t.Fatal("late entry changed scores")
	}
	g.move(30 * time.Second)
	g.result()
	g.ticks(3 * game.Hz)
	if g.State().Round != 3 || len(g.State().Players) != 2 || len(g.Frame(false).Snakes) != 2 {
		t.Fatal("expired entrant carried over to a new round")
	}
}

func TestIncompleteLatePlayerWaitsWhileOtherPlayersContinue(t *testing.T) {
	t.Parallel()
	g, a, _ := playing(t, 10, 1)
	g.ticks(game.Hz)
	keyboard := g.admit(wire.Mode_KEYBOARD).Device
	g.act(keyboard, wire.Action_ADD)
	late := g.State().Players[2]
	g.send(keyboard, &wire.Command{Action: wire.Action_EDIT, Player: late.Id, LeftKey: "KeyA"})
	g.reject(a.Device, &wire.Command{Action: wire.Action_EDIT, Player: g.State().Players[0].Id, Name: "New"})
	g.result()
	g.ticks(3 * game.Hz)
	if g.State().Round != 2 || !late.Pending || late.Alive || len(g.Frame(true).Snakes) != 2 {
		t.Fatal("an incomplete player entered or blocked the next round")
	}
	g.act(g.State().Host, wire.Action_RESTART)
	if !late.Pending || len(g.Frame(true).Snakes) != 2 {
		t.Fatal("restart admitted an incomplete player")
	}
	g.send(keyboard, &wire.Command{Action: wire.Action_EDIT, Player: late.Id, RightKey: "KeyD"})
	if !late.Pending || late.Alive || len(g.Frame(true).Snakes) != 2 {
		t.Fatal("completing setup changed the current round")
	}
	g.result()
	g.ticks(3 * game.Hz)
	if late.Pending || !late.Alive || late.Score != 0 || len(g.Frame(true).Snakes) != 3 {
		t.Fatal("completed player missed the next round")
	}
	g.reject(keyboard, &wire.Command{Action: wire.Action_EDIT, Player: late.Id, LeftKey: "KeyQ"})
}

func TestWaitingNeedsTwoConnectedPlayersWithControls(t *testing.T) {
	t.Parallel()
	g, _, b := playing(t, 10, 1)
	keyboard := g.admit(wire.Mode_KEYBOARD).Device
	g.act(keyboard, wire.Action_ADD)
	late := g.State().Players[2]
	g.Disconnect(b.Device, g.now)
	g.result()
	g.ticks(3 * game.Hz)
	if g.State().Phase != wire.Phase_WAITING || !late.Pending {
		t.Fatal("an incomplete slot counted toward continuation")
	}
	g.reject(g.State().Host, &wire.Command{Action: wire.Action_RESTART})
	g.act(keyboard, wire.Action_ADD)
	other := g.State().Players[3]
	if late.Name == other.Name || late.Color == other.Color || other.Color == 0 {
		t.Fatal("empty slots did not reserve distinct identities")
	}
	g.send(keyboard, &wire.Command{Action: wire.Action_EDIT, Player: late.Id, RightKey: "KeyD"})
	g.send(keyboard, &wire.Command{Action: wire.Action_EDIT, Player: other.Id, LeftKey: "KeyQ"})
	if g.Running() || !other.Pending {
		t.Fatal("partial key assignments ended the wait")
	}
	g.send(keyboard, &wire.Command{Action: wire.Action_EDIT, Player: other.Id, RightKey: "KeyW"})
	if !g.Running() || g.State().Round != 2 || len(g.Frame(true).Snakes) != 3 || !other.Alive || late.Alive || !late.Pending {
		t.Fatal("waiting did not admit exactly the complete and reserved players")
	}
}

func TestWaitingRestartsAutomaticallyWithScores(t *testing.T) {
	t.Parallel()
	g, a, _ := playing(t, 1, 2)
	host := g.State().Host
	g.Disconnect(a.Device, g.now)
	g.result()
	g.ticks(3 * game.Hz)
	if g.State().Phase != wire.Phase_WAITING || g.Running() || g.Frame(false) != nil {
		t.Fatal("started without a second connected player or won without the lead")
	}
	if _, err := g.recover(a); err != nil {
		t.Fatal(err)
	}
	if !g.Running() || g.State().Round != 2 {
		t.Fatal("second connected player did not restart play")
	}
	g.act(host, wire.Action_RESTART)
	if !g.Frame(false).Replace || g.State().Players[0].Score+g.State().Players[1].Score != 1 {
		t.Fatal("restart did not replace the field and retain scores")
	}
	g.act(host, wire.Action_RESET)
	for _, p := range g.State().Players {
		if p.Score != 0 || p.Pending || p.Alive {
			t.Fatal("match reset kept stale player state")
		}
	}
	g.act(host, wire.Action_START)
	if g.State().Round != 1 || !g.Running() {
		t.Fatal("rematch did not start with the same players")
	}
}

func TestIdleDeadlines(t *testing.T) {
	t.Parallel()
	for _, phase := range []string{"empty", "lobby", "paused", "waiting", "standings"} {
		t.Run(phase, func(t *testing.T) {
			t.Parallel()
			var g *table
			if phase == "empty" || phase == "lobby" {
				g = newTable(t)
				w := g.admit(wire.Mode_TOUCH)
				if phase == "empty" {
					g.Disconnect(w.Device, g.now)
					g.move(5*time.Minute - time.Nanosecond)
					if g.Closed() != "" {
						t.Fatal("empty room closed too soon")
					}
					g.move(time.Nanosecond)
					if g.Closed() == "" {
						t.Fatal("empty room did not expire after five minutes")
					}
					return
				}
				g.move(14 * time.Minute)
				g.send(w.Device, &wire.Command{Action: wire.Action_CONFIGURE, Settings: rules.Defaults()})
				if g.State().IdleSeconds != 0 {
					t.Fatal("deliberate action did not clear warning")
				}
			} else {
				target := 10.0
				if phase == "standings" {
					target = 1
				}
				var b *wire.Welcome
				g, _, b = playing(t, target, 1)
				g.move(time.Hour)
				if g.Closed() != "" || g.State().IdleSeconds != 0 {
					t.Fatal("active room was subject to idle expiry")
				}
				if phase == "paused" {
					g.act(g.State().Host, wire.Action_PAUSE)
				} else {
					if phase == "waiting" {
						g.Disconnect(b.Device, g.now)
					}
					g.result()
					g.ticks(3 * game.Hz)
				}
			}
			g.move(14*time.Minute - time.Nanosecond)
			if g.State().IdleSeconds != 0 {
				t.Fatal("idle warning appeared early")
			}
			g.move(time.Nanosecond)
			if g.State().IdleSeconds != 60 {
				t.Fatal("idle warning did not appear at one minute")
			}
			g.reject(g.State().Host, &wire.Command{Action: wire.Action_SYNC})
			g.move(time.Minute - time.Nanosecond)
			if g.Closed() != "" || g.State().IdleSeconds != 1 {
				t.Fatal("idle deadline shifted")
			}
			g.move(time.Nanosecond)
			if g.Closed() == "" {
				t.Fatal("room did not close at deadline")
			}
		})
	}
}
