package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/wiktor-jedski/achtung/internal/wire"
	"google.golang.org/protobuf/proto"
)

type client struct {
	conn                             *websocket.Conn
	seq, player                      uint32
	turn                             int
	ack                              chan *wire.Event
	room                             atomic.Pointer[wire.RoomState]
	changed                          chan struct{}
	updates, inputs, acks, rematches atomic.Uint64
	lastUpdate                       atomic.Int64
}

type counts struct {
	updates, inputs, acks, rematches uint64
}

func (c *client) counts() counts {
	return counts{c.updates.Load(), c.inputs.Load(), c.acks.Load(), c.rematches.Load()}
}

func (w *workload) join(c *client, room, i int, code string) error {
	ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
	defer cancel()
	// Only dial the operator's endpoint. Do not follow redirects to other servers.
	conn, response, err := websocket.Dial(ctx, w.endpoint, &websocket.DialOptions{HTTPClient: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}})
	if err != nil {
		if response != nil {
			return fmt.Errorf("WebSocket handshake failed (HTTP %d)", response.StatusCode)
		}
		return errors.New("WebSocket dial failed")
	}
	conn.SetReadLimit(8 << 20) // Full trail snapshots can exceed the default 32 KiB.
	c.conn = conn
	c.ack = make(chan *wire.Event)
	if i == 0 {
		c.changed = make(chan struct{}, 1)
	}
	w.workers.Go(func() {
		if err := c.read(w.ctx); err != nil {
			w.cancel(fmt.Errorf("room %d device %d: %w", room, i+1, err))
		}
	})
	cmd := &wire.Command{Action: wire.Action_JOIN, Code: code, Mode: wire.Mode_KEYBOARD}
	if i == 0 {
		cmd.Action = wire.Action_CREATE
	} else if i >= w.players {
		cmd.Mode = wire.Mode_SPECTATOR
	}
	event, err := c.request(w.ctx, cmd)
	if err != nil {
		return err
	}
	if event.Welcome == nil || c.room.Load().GetCode() == "" {
		return errors.New("incomplete admission")
	}
	if i >= w.players {
		return nil
	}
	_, err = c.request(w.ctx, &wire.Command{
		Action: wire.Action_ADD, Name: fmt.Sprintf("Load %d", i+1), Color: uint32(i + 1),
		LeftKey: fmt.Sprintf("Key%c", 'A'+i), RightKey: fmt.Sprintf("Key%c", 'I'+i),
	})
	if err != nil {
		return err
	}
	for _, p := range c.room.Load().Players {
		if p.Device == event.Welcome.Device {
			c.player = p.Id
			return nil
		}
	}
	return errors.New("missing player after ADD")
}

func (c *client) read(ctx context.Context) error {
	var round, tick uint32
	for {
		// The room writer sends CLOSE before closing every socket on cancellation.
		kind, data, err := c.conn.Read(context.Background())
		if err != nil {
			return fmt.Errorf("connection lost (status %d)", websocket.CloseStatus(err))
		}
		var ev wire.Event
		if kind != websocket.MessageBinary || proto.Unmarshal(data, &ev) != nil {
			return errors.New("invalid binary event")
		}
		if ev.Error != "" {
			return fmt.Errorf("server rejected command %d", ev.Seq)
		}
		if ev.Closed != "" {
			return errors.New("room closed unexpectedly")
		}
		if ev.Room != nil {
			c.room.Store(ev.Room)
			select {
			case c.changed <- struct{}{}:
			default:
			}
		}
		if f := ev.Frame; f != nil {
			phase := c.room.Load().GetPhase()
			active := phase == wire.Phase_WARMUP || phase == wire.Phase_LIVE || phase == wire.Phase_RESULT
			if active {
				if f.Round == round && f.Tick > tick {
					c.lastUpdate.Store(time.Now().UnixNano())
				}
				c.updates.Add(1)
			}
			round, tick = f.Round, f.Tick
		}
		if ev.Seq != 0 {
			select {
			case c.ack <- &ev:
			case <-ctx.Done():
				return context.Cause(ctx)
			}
		}
	}
}

func (c *client) steer(ctx context.Context, left, right bool) error {
	return c.write(ctx, &wire.Command{Action: wire.Action_STEER, Player: c.player, Left: left, Right: right})
}

func (c *client) write(ctx context.Context, cmd *wire.Command) error {
	c.seq++
	cmd.Seq = c.seq
	data, err := proto.Marshal(cmd)
	if err != nil || c.conn.Write(ctx, websocket.MessageBinary, data) != nil {
		return fmt.Errorf("%s write failed", cmd.Action)
	}
	return nil
}

// The protocol acknowledges control commands after their state changes. Steering
// has no separate success event, so each client has at most one pending reply.
func (c *client) request(parent context.Context, cmd *wire.Command) (*wire.Event, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	if err := c.write(ctx, cmd); err != nil {
		return nil, err
	}
	select {
	case event := <-c.ack:
		if event.Seq != cmd.Seq {
			return nil, fmt.Errorf("unexpected ACK for %s", cmd.Action)
		}
		c.acks.Add(1)
		return event, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("no ACK for %s", cmd.Action)
	}
}
