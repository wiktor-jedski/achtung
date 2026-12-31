package server_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/wiktor-jedski/achtung/internal/rules"
	"github.com/wiktor-jedski/achtung/internal/server"
	"github.com/wiktor-jedski/achtung/internal/wire"
	"google.golang.org/protobuf/proto"
)

type endpoint struct {
	*server.Server
	public, private *httptest.Server
}

func serve(t *testing.T, cfg server.Config) *endpoint {
	t.Helper()
	s := server.New(cfg)
	public := httptest.NewServer(s.Handler(os.DirFS("../../web")))
	private := httptest.NewServer(s.Operations())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := s.Shutdown(ctx); err != nil {
			t.Error(err)
		}
		public.Close()
		private.Close()
	})
	return &endpoint{s, public, private}
}

type client struct {
	t           *testing.T
	conn        *websocket.Conn
	seq         uint32
	device      uint32
	code, token string
}

func dial(t *testing.T, url string, header http.Header) *client {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, url+"/ws", &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(8 << 20)
	t.Cleanup(func() { conn.CloseNow() })
	return &client{t: t, conn: conn}
}

func (c *client) send(cmd *wire.Command) {
	c.t.Helper()
	c.seq++
	cmd.Seq = c.seq
	data, err := proto.Marshal(cmd)
	if err != nil {
		c.t.Fatal(err)
	}
	if err = c.conn.Write(c.t.Context(), websocket.MessageBinary, data); err != nil {
		c.t.Fatal(err)
	}
}

func (c *client) until(matches func(*wire.Event) bool) *wire.Event {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(c.t.Context(), 4*time.Second)
	defer cancel()
	for {
		kind, data, err := c.conn.Read(ctx)
		if err != nil {
			c.t.Fatal(err)
		}
		e := &wire.Event{}
		if kind != websocket.MessageBinary || proto.Unmarshal(data, e) != nil {
			c.t.Fatal("bad server event")
		}
		if matches(e) {
			return e
		}
		if e.Closed != "" || e.Error != "" {
			c.t.Fatal("unexpected rejection:", e.Closed, e.Error)
		}
	}
}

func (c *client) request(cmd *wire.Command) *wire.Event {
	c.t.Helper()
	c.send(cmd)
	return c.until(func(e *wire.Event) bool { return e.Seq == c.seq })
}

func (c *client) accept(cmd *wire.Command) *wire.Event {
	c.t.Helper()
	e := c.request(cmd)
	if e.Error != "" {
		c.t.Fatal(e.Error)
	}
	if e.Welcome != nil {
		c.device, c.code, c.token = e.Welcome.Device, e.Room.Code, e.Welcome.Token
	}
	return e
}

func (c *client) reject(cmd *wire.Command) {
	c.t.Helper()
	if c.request(cmd).Error == "" {
		c.t.Fatalf("accepted %s", cmd.Action)
	}
}

func TestDeviceRecoveryRevocationAndShutdown(t *testing.T) {
	t.Parallel()
	e := serve(t, server.Defaults())
	connect := func() *client { return dial(t, e.public.URL, nil) }
	host := connect()
	host.accept(&wire.Command{Action: wire.Action_CREATE, Mode: wire.Mode_KEYBOARD})
	host.send(&wire.Command{Action: wire.Action_ADD})
	add := host.until(func(e *wire.Event) bool { return e.Room != nil || e.Seq == host.seq })
	if add.Seq != 0 || len(add.GetRoom().GetPlayers()) != 1 {
		t.Fatal("expected a new slot before the ADD acknowledgement")
	}
	first := add.Room.Players[0]
	if first.Name == "" || first.Color == 0 || first.LeftKey != "" || first.RightKey != "" {
		t.Fatal("missing automatic identity or unexpected bindings")
	}
	host.until(func(e *wire.Event) bool { return e.Seq == host.seq && e.Error == "" })
	host.accept(&wire.Command{Action: wire.Action_EDIT, Player: first.Id, LeftKey: "KeyA"})
	host.accept(&wire.Command{Action: wire.Action_EDIT, Player: first.Id, RightKey: "KeyB"})
	host.accept(&wire.Command{Action: wire.Action_ADD, LeftKey: "KeyC", RightKey: "KeyD"})
	if !regexp.MustCompile(`^[a-hj-np-z2-9]{6}$`).MatchString(host.code) {
		t.Fatal("invalid generated room code")
	}
	mixed := strings.ToUpper(host.code[:3]) + host.code[3:]
	guest := connect()
	guest.accept(&wire.Command{Action: wire.Action_JOIN, Code: mixed, Mode: wire.Mode_TOUCH})
	if guest.code != host.code {
		t.Fatal("join changed the room code")
	}
	host.conn.CloseNow()
	guest.until(func(e *wire.Event) bool { return e.Room != nil && !e.Room.Devices[0].Connected })
	recovered := connect()
	recovery := &wire.Command{Action: wire.Action_RECOVER, Code: mixed, Token: host.token}
	state := recovered.accept(recovery).Room
	if state.Code != host.code || state.Host != host.device || recovered.device != host.device || state.Devices[0].Mode != wire.Mode_KEYBOARD || len(state.Players) != 2 {
		t.Fatal("recovery lost room, host, device mode or players")
	}
	p := state.Players[0]
	if p.Name != first.Name || p.Color != first.Color || p.LeftKey != "KeyA" || p.RightKey != "KeyB" || state.Players[1].LeftKey != "KeyC" {
		t.Fatal("partial edits or recovery lost identity or bindings")
	}
	recovered.send(&wire.Command{Action: wire.Action_LEAVE})
	guest.until(func(e *wire.Event) bool {
		return e.Room != nil && e.Room.Host == guest.device && len(e.Room.Players) == 0
	})
	stale := connect()
	stale.reject(recovery)
	stale.conn.CloseNow()
	unassigned := connect()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := e.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*client{guest, unassigned} {
		end := c.until(func(e *wire.Event) bool { return e.Closed != "" })
		if !strings.Contains(end.Closed, "Reload") {
			t.Fatal("shutdown did not offer reload")
		}
	}
}

func TestAdmissionRejectsMalformedCodesAndReservedValues(t *testing.T) {
	t.Parallel()
	cfg := server.Defaults()
	cfg.RoomsPerIP = 1 // Invalid modes must not spend the creation allowance.
	e := serve(t, cfg)
	host := dial(t, e.public.URL, nil)
	host.reject(&wire.Command{Action: wire.Action_CREATE})
	host.reject(&wire.Command{Action: wire.Action_CREATE, Mode: wire.Mode(3)})
	host.accept(&wire.Command{Action: wire.Action_CREATE, Mode: wire.Mode_TOUCH})
	guest := dial(t, e.public.URL, nil)
	guest.reject(&wire.Command{Action: wire.Action_JOIN, Code: host.code})
	guest.reject(&wire.Command{Action: wire.Action_JOIN, Code: host.code, Mode: wire.Mode(-1)})
	for _, code := range []string{"", host.code[:5], host.code + "2", " " + host.code, host.code + "\n", "abcdi2", "abcdO2", "abcdK2", "abcdſ2"} {
		guest.reject(&wire.Command{Action: wire.Action_JOIN, Code: code, Mode: wire.Mode_KEYBOARD})
	}
	guest.accept(&wire.Command{Action: wire.Action_JOIN, Code: strings.ToUpper(host.code), Mode: wire.Mode_KEYBOARD})
	recovered := dial(t, e.public.URL, nil)
	recovered.reject(&wire.Command{Action: wire.Action(4), Mode: wire.Mode_KEYBOARD})
	recovered.reject(&wire.Command{Action: wire.Action_RECOVER, Code: host.code + " ", Token: guest.token})
	recovered.accept(&wire.Command{Action: wire.Action_RECOVER, Code: strings.ToUpper(host.code), Token: guest.token})
	if recovered.device != guest.device || recovered.code != host.code {
		t.Fatal("recovery changed device or room")
	}
}

func TestDirectInviteRoutes(t *testing.T) {
	t.Parallel()
	e := serve(t, server.Defaults())
	for _, code := range []string{"abc234", "AbC234"} {
		res, err := http.Get(e.public.URL + "/r/" + code)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
			t.Fatalf("invite page: %s %s", res.Status, res.Header.Get("Content-Type"))
		}
	}
}

func TestPublicRoutesExcludeOperations(t *testing.T) {
	t.Parallel()
	e := serve(t, server.Defaults())
	for _, p := range []string{"/healthz", "/readyz", "/metrics"} {
		for addr, expected := range map[string]int{e.public.URL: 404, e.private.URL: 200} {
			res, err := http.Get(addr + p)
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(res.Body)
			res.Body.Close()
			if err != nil || res.StatusCode != expected {
				t.Fatalf("%s: %d %v", p, res.StatusCode, err)
			}
			if p == "/metrics" && expected == 200 && !strings.Contains(string(data), "achtung_rooms 0") {
				t.Fatal("missing room metrics")
			}
		}
	}
}

func TestTransportAdmissionAndTrafficLimits(t *testing.T) {
	t.Parallel()
	cfg := server.Defaults()
	cfg.Sockets, cfg.Failures, cfg.RoomsPerIP, cfg.Actions, cfg.Steering = 2, 1, 1, 3, 2
	cfg.TrustProxy = true
	cfg.Origin = "https://achtung.jedski.pl"
	e := serve(t, cfg)
	first := http.Header{"X-Forwarded-For": {"203.0.113.1, 192.0.2.1"}}
	a := dial(t, e.public.URL, first)
	second := http.Header{"X-Forwarded-For": {"203.0.113.2, 192.0.2.1"}}
	b := dial(t, e.public.URL, second)
	for _, tc := range []struct {
		header http.Header
		code   int
	}{
		{second, 429}, {http.Header{"Origin": {"https://other.invalid"}}, 403}, {nil, 400},
	} {
		conn, resp, err := websocket.Dial(t.Context(), e.public.URL+"/ws", &websocket.DialOptions{HTTPHeader: tc.header})
		if err == nil {
			conn.CloseNow()
			t.Fatal("unexpected upgrade")
		}
		if resp == nil || resp.StatusCode != tc.code {
			t.Fatalf("want HTTP %d: %v", tc.code, err)
		}
	}
	a.accept(&wire.Command{Action: wire.Action_CREATE, Mode: wire.Mode_TOUCH})
	b.reject(&wire.Command{Action: wire.Action_CREATE, Mode: wire.Mode_TOUCH})
	b.reject(&wire.Command{Action: wire.Action_JOIN, Code: "BAD", Mode: wire.Mode_TOUCH})
	b.reject(&wire.Command{Action: wire.Action_JOIN, Code: a.code, Mode: wire.Mode_TOUCH})
	independent := dial(t, e.public.URL, http.Header{"X-Forwarded-For": {"192.0.2.2"}})
	independent.accept(&wire.Command{Action: wire.Action_JOIN, Code: a.code, Mode: wire.Mode_TOUCH})
	a.accept(&wire.Command{Action: wire.Action_ADD})
	independent.accept(&wire.Command{Action: wire.Action_ADD})
	player := a.accept(&wire.Command{Action: wire.Action_SYNC}).Room.Players[0]
	a.accept(&wire.Command{Action: wire.Action_START})
	a.send(&wire.Command{Action: wire.Action_STEER, Player: player.Id, Left: true})
	a.send(&wire.Command{Action: wire.Action_STEER, Player: player.Id, Right: true})
	last := a.seq
	a.reject(&wire.Command{Action: wire.Action_STEER, Player: player.Id})
	a.until(func(e *wire.Event) bool {
		for _, snake := range e.GetFrame().GetSnakes() {
			if snake.Player == player.Id && snake.Ack >= last {
				if snake.Ack != last || snake.Turn <= 0 {
					t.Fatal("over-limit release applied")
				}
				return true
			}
		}
		return false
	})
	a.reject(&wire.Command{Action: wire.Action_SYNC})
	a.send(&wire.Command{Action: wire.Action_SYNC})
	a.until(func(e *wire.Event) bool { return e.Error != "" })
	a.until(func(e *wire.Event) bool { return e.Closed != "" })
}

func TestRejectMalformedAndOversizedMessages(t *testing.T) {
	t.Parallel()
	e := serve(t, server.Defaults())
	c := dial(t, e.public.URL, nil)
	for i, kind := range []websocket.MessageType{websocket.MessageText, websocket.MessageBinary, websocket.MessageBinary} {
		if err := c.conn.Write(t.Context(), kind, []byte{0xff}); err != nil {
			t.Fatal(err)
		}
		c.until(func(e *wire.Event) bool { return e.Error != "" })
		if i == 2 {
			c.until(func(e *wire.Event) bool { return e.Closed != "" })
		}
	}
	large := dial(t, e.public.URL, nil)
	if err := large.conn.Write(t.Context(), websocket.MessageBinary, make([]byte, 4097)); err != nil {
		t.Fatal(err)
	}
	_, _, err := large.conn.Read(t.Context())
	if websocket.CloseStatus(err) != websocket.StatusMessageTooBig {
		t.Fatalf("oversize: %v", err)
	}
}

// The SYNC reply follows all earlier broadcasts on this socket.
func (c *client) syncSetup() *wire.RoomState {
	c.t.Helper()
	c.send(&wire.Command{Action: wire.Action_SYNC})
	e := c.until(func(e *wire.Event) bool { return e.Frame != nil || e.Seq == c.seq })
	if e.Frame != nil || e.Room == nil {
		c.t.Fatalf("device %d expected only room state during setup: %v", c.device, e)
	}
	return e.Room
}

func TestOnlyEntrantsReceiveSnapshotsAndDeltas(t *testing.T) {
	t.Parallel()
	cfg := server.Defaults()
	cfg.Seed = 367
	e := serve(t, cfg)
	phone := dial(t, e.public.URL, nil)
	phone.accept(&wire.Command{Action: wire.Action_CREATE, Mode: wire.Mode_TOUCH})
	phone.accept(&wire.Command{Action: wire.Action_ADD})
	keyboard := dial(t, e.public.URL, nil)
	keyboard.accept(&wire.Command{Action: wire.Action_JOIN, Code: phone.code, Mode: wire.Mode_KEYBOARD})
	keyboard.accept(&wire.Command{Action: wire.Action_ADD, LeftKey: "KeyZ", RightKey: "KeyX"})
	settings := rules.Defaults()
	settings.Values["warmup"] = 1
	phone.accept(&wire.Command{Action: wire.Action_CONFIGURE, Settings: settings})
	phone.accept(&wire.Command{Action: wire.Action_START})
	keyboard.until(func(e *wire.Event) bool { return len(e.GetFrame().GetTrails()) > 0 })
	guest := dial(t, e.public.URL, nil)
	guest.accept(&wire.Command{Action: wire.Action_JOIN, Code: phone.code, Mode: wire.Mode_TOUCH})
	for _, c := range []*client{phone, keyboard} {
		c.accept(&wire.Command{Action: wire.Action_SYNC})
		first := c.until(func(e *wire.Event) bool { return e.Frame != nil }).Frame
		next := c.until(func(e *wire.Event) bool { return e.Frame != nil }).Frame
		if !first.Replace || len(first.Trails) == 0 || next.Replace || next.Tick != first.Tick+2 || len(next.Trails) > 8 {
			t.Fatalf("device %d: invalid snapshot or delta: %d then %d", c.device, first.Tick, next.Tick)
		}
	}
	guest.syncSetup()
	guest.accept(&wire.Command{Action: wire.Action_ADD})
	phone.accept(&wire.Command{Action: wire.Action_PAUSE})
	for _, c := range []*client{phone, keyboard} {
		if !c.accept(&wire.Command{Action: wire.Action_SYNC}).Room.Paused {
			t.Fatal("missing pause")
		}
		frozen := c.until(func(e *wire.Event) bool { return e.Frame != nil }).Frame
		if !frozen.Replace || len(frozen.Trails) == 0 {
			t.Fatalf("device %d: incomplete paused snapshot", c.device)
		}
	}
	if state := guest.syncSetup(); !state.Paused || !state.Players[2].Pending {
		t.Fatal("late player did not stay in setup")
	}
	recovered := dial(t, e.public.URL, nil)
	recovered.accept(&wire.Command{Action: wire.Action_RECOVER, Code: guest.code, Token: guest.token})
	recovered.syncSetup()
	phone.accept(&wire.Command{Action: wire.Action_RESTART})
	first := recovered.until(func(e *wire.Event) bool { return e.Frame != nil }).Frame
	if !first.Replace || first.Round != 2 || len(first.Snakes) != 3 {
		t.Fatal("late player did not enter with a full snapshot of the next round")
	}
}
