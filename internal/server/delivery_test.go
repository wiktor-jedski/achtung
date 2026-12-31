package server_test

import (
	"context"
	"net"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wiktor-jedski/achtung/internal/server"
	"github.com/wiktor-jedski/achtung/internal/wire"
)

// Stop the second socket at the transport, not inside the room or its queue.
type links struct {
	net.Listener
	count            int
	stall            atomic.Bool
	release, waiting chan struct{}
	once             sync.Once
}

func (l *links) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	l.count++
	if err == nil && l.count == 2 {
		return &link{conn, l}, nil
	}
	return conn, err
}

type link struct {
	net.Conn
	links *links
}

func (l *link) Write(b []byte) (int, error) {
	if l.links.stall.Load() {
		l.links.once.Do(func() { close(l.links.waiting) })
		<-l.links.release
	}
	return l.Conn.Write(b)
}

func TestStalledViewerRecoversWithoutStoppingOtherDevices(t *testing.T) {
	t.Parallel()
	s := server.New(server.Defaults())
	h := httptest.NewUnstartedServer(s.Handler(os.DirFS("../../dist")))
	netw := &links{Listener: h.Listener, release: make(chan struct{}), waiting: make(chan struct{})}
	h.Listener = netw
	h.Start()
	t.Cleanup(func() {
		h.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := s.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	release := sync.OnceFunc(func() { close(netw.release) })
	defer release()
	fast := dial(t, h.URL, nil)
	fast.accept(&wire.Command{Action: wire.Action_CREATE, Mode: wire.Mode_KEYBOARD})
	slow := dial(t, h.URL, nil)
	slow.accept(&wire.Command{Action: wire.Action_JOIN, Code: fast.code})
	for _, keys := range [][2]string{{"KeyA", "KeyD"}, {"KeyJ", "KeyL"}} {
		fast.accept(&wire.Command{Action: wire.Action_ADD, LeftKey: keys[0], RightKey: keys[1]})
	}
	for _, p := range fast.accept(&wire.Command{Action: wire.Action_SYNC}).Room.Players {
		fast.send(&wire.Command{Action: wire.Action_STEER, Player: p.Id, Left: true, Right: true})
	}
	fast.accept(&wire.Command{Action: wire.Action_START})
	slow.until(func(e *wire.Event) bool { return e.Frame != nil })
	netw.stall.Store(true)
	select {
	case <-netw.waiting:
	case <-time.After(2 * time.Second):
		t.Fatal("no spectator frames")
	}
	start := fast.until(func(e *wire.Event) bool { return e.Frame != nil }).Frame.Tick
	fast.until(func(e *wire.Event) bool { return e.Frame.GetTick() >= start+12 })
	release()
	full := slow.until(func(e *wire.Event) bool { return e.Frame.GetReplace() }).Frame
	if full.Tick <= start || len(full.Snakes) != 2 {
		t.Fatal("stale or incomplete recovery")
	}
	next := slow.until(func(e *wire.Event) bool { return e.Frame != nil }).Frame
	if next.Tick != full.Tick+2 || next.Replace {
		t.Fatal("missing incremental update after recovery")
	}
}
