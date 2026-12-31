package server

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/wiktor-jedski/achtung/internal/wire"
	"google.golang.org/protobuf/proto"
)

const (
	roomLimit = 5
	alphabet  = "abcdefghjklmnpqrstuvwxyz23456789"
)

type Server struct {
	config   Config
	metrics  *telemetry
	mu       sync.Mutex
	clients  map[netip.Addr]*quota
	cleanup  time.Time
	rooms    map[string]*owner
	slots    [roomLimit]bool
	stopping bool
	stop     chan struct{}
	work     sync.WaitGroup
}

func New(config Config) *Server {
	return &Server{config: config, metrics: newTelemetry(), clients: make(map[netip.Addr]*quota), rooms: make(map[string]*owner), stop: make(chan struct{})}
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	if !s.stopping {
		s.stopping = true
		close(s.stop)
	}
	s.mu.Unlock()
	done := make(chan struct{})
	go func() { s.work.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) route(cmd *wire.Command, q *quota) (*owner, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return nil, errors.New("Server restarting. Reload to reconnect.")
	}
	now := time.Now()
	var code [6]byte
	if cmd.Action != wire.Action_CREATE {
		if q.failures.full(now, time.Minute, s.config.Failures) {
			return nil, errors.New("Too many failed joins. Wait a minute.")
		}
		if len(cmd.Code) == len(code) {
			// Fold ASCII only. The registry contains only generated codes.
			for i := range code {
				c := cmd.Code[i]
				if c >= 'A' && c <= 'Z' {
					c += 'a' - 'A'
				}
				code[i] = c
			}
			if o := s.rooms[string(code[:])]; o != nil {
				cmd.Code = o.code
				return o, nil
			}
		}
		q.failures.add(now, s.config.Failures)
		return nil, errors.New("Room not found. Check the code.")
	}
	if len(s.rooms) >= roomLimit {
		return nil, errors.New("All rooms are in use. Try again later.")
	}
	if !q.creates.allow(now, 10*time.Minute, s.config.RoomsPerIP) {
		return nil, errors.New("Too many rooms created. Try again in ten minutes.")
	}
	for {
		rand.Read(code[:])
		for i, b := range code {
			code[i] = alphabet[b&31]
		}
		if s.rooms[string(code[:])] == nil {
			break
		}
	}
	slot := 0
	for s.slots[slot] {
		slot++
	}
	s.slots[slot] = true
	seed := s.config.Seed
	if seed == 0 {
		var b [8]byte
		rand.Read(b[:])
		seed = binary.LittleEndian.Uint64(b[:])
	}
	o := newOwner(s, string(code[:]), slot, seed+uint64(slot))
	s.rooms[o.code] = o
	s.metrics.rooms.Inc()
	s.work.Add(1)
	go o.run()
	return o, nil
}

func (s *Server) retire(o *owner) {
	s.mu.Lock()
	delete(s.rooms, o.code)
	s.slots[o.slot] = false
	s.mu.Unlock()
	s.metrics.rooms.Dec()
	s.metrics.players.Sub(float64(o.players))
	s.work.Done()
}

// The room never performs socket I/O. Only the writer reads from this outbox.
type peer struct {
	box     *outbox
	cancel  context.CancelFunc
	metrics *telemetry
}

func (p *peer) send(event *wire.Event) {
	if !p.box.push(packet{data: encode(event), terminal: event.Closed != ""}, nil) {
		p.cancel()
	}
}

func (p *peer) reject(seq uint32, reason, message string) {
	p.metrics.errors.WithLabelValues(reason).Inc()
	p.send(&wire.Event{Seq: seq, Error: message})
}

func (p *peer) write(ctx context.Context, conn *websocket.Conn, stop <-chan struct{}) {
	defer p.cancel()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-stop:
			// This includes sockets that have not joined a room yet.
			stop = nil
			p.send(&wire.Event{Closed: "Server restarting. Reload to reconnect."})
		case <-ticker.C:
			start := time.Now()
			pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(pingCtx)
			cancel()
			if err != nil {
				return
			}
			p.metrics.rtt.Observe(time.Since(start).Seconds())
		case <-p.box.ready:
			for {
				msg, ok := p.box.pop()
				if !ok {
					break
				}
				writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
				err := conn.Write(writeCtx, websocket.MessageBinary, msg.data)
				cancel()
				if err != nil {
					return
				}
				p.metrics.out.Add(float64(len(msg.data)))
				if msg.terminal {
					return
				}
			}
		}
	}
}

func validAdmission(cmd *wire.Command) bool {
	if cmd.Action == wire.Action_RECOVER {
		return cmd.Mode == 0
	}
	return (cmd.Action == wire.Action_JOIN || cmd.Action == wire.Action_CREATE && cmd.Code == "") &&
		cmd.Token == "" && (cmd.Mode == wire.Mode_KEYBOARD || cmd.Mode == wire.Mode_TOUCH)
}

func (s *Server) socket(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" && s.config.Origin != "" && origin != s.config.Origin {
		http.Error(w, "Origin rejected", http.StatusForbidden)
		return
	}
	ip, ok := s.config.address(r)
	if !ok {
		http.Error(w, "Missing client address", http.StatusBadRequest)
		return
	}
	q := s.reserve(ip, time.Now())
	if q == nil {
		http.Error(w, "Connection limit reached", http.StatusTooManyRequests)
		return
	}
	defer s.release(q)
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(int64(s.config.Message))
	ctx, cancel := context.WithCancel(context.Background())
	p := &peer{newOutbox(), cancel, s.metrics}
	written := make(chan struct{})
	go func() { defer close(written); p.write(ctx, conn, s.stop) }()
	defer func() { cancel(); <-written }()
	var o *owner
	defer func() {
		if o != nil {
			select {
			case o.requests <- request{peer: p}:
			case <-o.done:
			}
		}
	}()
	var last uint32
	var strikes int
	var lobby window
	admission, endAdmission := context.WithTimeout(ctx, 10*time.Second)
	defer endAdmission()
	for {
		readCtx := ctx
		if o == nil {
			readCtx = admission
		}
		kind, data, err := conn.Read(readCtx)
		if err != nil {
			return
		}
		p.metrics.in.Add(float64(len(data)))
		cmd := new(wire.Command)
		if kind != websocket.MessageBinary || len(data) == 0 ||
			(proto.UnmarshalOptions{RecursionLimit: 12}).Unmarshal(data, cmd) != nil ||
			len(cmd.ProtoReflect().GetUnknown()) > 0 || cmd.Seq <= last ||
			cmd.Action == wire.Action_INVALID || wire.Action_name[int32(cmd.Action)] == "" {
			p.reject(cmd.Seq, "malformed", "Invalid message or sequence.")
			strikes++
		} else if o == nil {
			last = cmd.Seq
			if !validAdmission(cmd) || !lobby.allow(time.Now(), time.Second, s.config.Actions) {
				p.reject(cmd.Seq, "admission", "Create or join a room first.")
				strikes++
			} else {
				candidate, err := s.route(cmd, q)
				if err != nil {
					p.reject(cmd.Seq, "admission", err.Error())
					continue
				}
				admitted := make(chan bool, 1)
				select {
				case candidate.requests <- request{peer: p, cmd: cmd, admitted: admitted}:
				case <-candidate.done:
					p.reject(cmd.Seq, "admission", "Room closed.")
					continue
				}
				select {
				case success := <-admitted:
					if success {
						o = candidate
						endAdmission()
					} else {
						s.mu.Lock()
						q.failures.add(time.Now(), s.config.Failures)
						s.mu.Unlock()
					}
				case <-candidate.done:
					return
				}
			}
		} else {
			last = cmd.Seq
			select {
			case o.requests <- request{peer: p, cmd: cmd}:
			case <-o.done:
				<-written
				return
			case <-ctx.Done():
				return
			}
		}
		if strikes >= 3 {
			slog.Warn("closing malformed connection")
			p.send(&wire.Event{Closed: "Too many invalid messages."})
			<-written
			return
		}
	}
}
