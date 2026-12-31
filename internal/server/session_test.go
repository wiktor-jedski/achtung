package server_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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
	public := httptest.NewServer(s.Handler(os.DirFS("../../dist")))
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
	host.accept(&wire.Command{Action: wire.Action_ADD, LeftKey: "KeyA", RightKey: "KeyB"})
	host.accept(&wire.Command{Action: wire.Action_ADD, LeftKey: "KeyC", RightKey: "KeyD"})
	guest := connect()
	guest.accept(&wire.Command{Action: wire.Action_JOIN, Code: host.code})
	host.conn.CloseNow()
	guest.until(func(e *wire.Event) bool { return e.Room != nil && !e.Room.Devices[0].Connected })
	recovered := connect()
	recovery := &wire.Command{Action: wire.Action_RECOVER, Code: host.code, Token: host.token}
	state := recovered.accept(recovery).Room
	if state.Host != host.device || recovered.device != host.device || len(state.Players) != 2 || state.Players[1].LeftKey != "KeyC" {
		t.Fatal("recovery lost host or bindings")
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
	for _, viewer := range []*client{guest, unassigned} {
		end := viewer.until(func(e *wire.Event) bool { return e.Closed != "" })
		if !strings.Contains(end.Closed, "Reload") {
			t.Fatal("shutdown did not offer reload")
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
	b.reject(&wire.Command{Action: wire.Action_CREATE})
	b.reject(&wire.Command{Action: wire.Action_JOIN, Code: "BAD"})
	b.reject(&wire.Command{Action: wire.Action_JOIN, Code: a.code})
	independent := dial(t, e.public.URL, http.Header{"X-Forwarded-For": {"192.0.2.2"}})
	independent.accept(&wire.Command{Action: wire.Action_JOIN, Code: a.code})
	a.accept(&wire.Command{Action: wire.Action_ADD})
	player := a.accept(&wire.Command{Action: wire.Action_SYNC}).Room.Players[0]
	a.send(&wire.Command{Action: wire.Action_STEER, Player: player.Id, Left: true})
	a.send(&wire.Command{Action: wire.Action_STEER, Player: player.Id, Right: true})
	a.reject(&wire.Command{Action: wire.Action_STEER, Player: player.Id, Left: true, Right: true})
	if a.accept(&wire.Command{Action: wire.Action_SYNC}).Room.Players[0].Ready {
		t.Fatal("over-limit input applied")
	}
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

func TestControllerReceivesNoGeometryAndSpectatorGetsSnapshot(t *testing.T) {
	t.Parallel()
	cfg := server.Defaults()
	cfg.Seed = 367
	e := serve(t, cfg)
	phone := dial(t, e.public.URL, nil)
	phone.accept(&wire.Command{Action: wire.Action_CREATE, Mode: wire.Mode_CONTROLLER})
	phone.accept(&wire.Command{Action: wire.Action_ADD})
	keyboard := dial(t, e.public.URL, nil)
	keyboard.accept(&wire.Command{Action: wire.Action_JOIN, Code: phone.code, Mode: wire.Mode_KEYBOARD})
	keyboard.accept(&wire.Command{Action: wire.Action_ADD, LeftKey: "KeyZ", RightKey: "KeyX"})
	settings := rules.Defaults()
	settings.Values["warmup"] = 1
	phone.accept(&wire.Command{Action: wire.Action_CONFIGURE, Settings: settings})
	players := phone.accept(&wire.Command{Action: wire.Action_SYNC}).Room.Players
	for i, c := range []*client{phone, keyboard} {
		c.send(&wire.Command{Action: wire.Action_STEER, Player: players[i].Id, Left: true, Right: true})
	}
	phone.until(func(e *wire.Event) bool { return e.Room != nil && e.Room.Players[0].Ready && e.Room.Players[1].Ready })
	phone.accept(&wire.Command{Action: wire.Action_START})
	keyboard.until(func(e *wire.Event) bool { return len(e.GetFrame().GetTrails()) > 0 })
	viewer := dial(t, e.public.URL, nil)
	viewer.accept(&wire.Command{Action: wire.Action_JOIN, Code: phone.code})
	first := viewer.until(func(e *wire.Event) bool { return e.Frame != nil }).Frame
	next := viewer.until(func(e *wire.Event) bool { return e.Frame != nil }).Frame
	if !first.Replace || len(first.Trails) == 0 || next.Replace || next.Tick != first.Tick+2 || len(next.Trails) > 8 {
		t.Fatalf("invalid snapshot or delta: %d then %d", first.Tick, next.Tick)
	}
	phone.send(&wire.Command{Action: wire.Action_PAUSE})
	phone.until(func(e *wire.Event) bool {
		if e.Frame != nil {
			t.Fatal("controller received arena data")
		}
		return e.Room.GetPaused()
	})
}
