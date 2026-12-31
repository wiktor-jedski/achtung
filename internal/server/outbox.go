package server

import (
	"sync"

	"github.com/wiktor-jedski/achtung/internal/wire"
	"google.golang.org/protobuf/proto"
)

// A packet's bytes are immutable and can be shared by all devices.
type packet struct {
	data                      []byte
	arena, recovery, terminal bool
}

func encode(event *wire.Event) []byte {
	data, err := proto.Marshal(event)
	if err != nil {
		panic(err) // All server messages contain validated UTF-8.
	}
	return data
}

const frameLimit = 4

type outbox struct {
	mu                 sync.Mutex
	ready              chan struct{}
	queue              []packet
	frames             int
	recovering, closed bool
}

func newOutbox() *outbox {
	return &outbox{ready: make(chan struct{}, 1), queue: make([]packet, 0, 24)}
}

func (o *outbox) push(p packet, snapshot func() []byte) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return true // Let the writer finish the terminal event already queued.
	}
	if p.arena && o.frames >= frameLimit {
		if o.recovering {
			return false
		}
		// Retain reliable controls in order. Discard only stale geometry.
		kept := o.queue[:0]
		for _, old := range o.queue {
			if !old.arena {
				kept = append(kept, old)
			}
		}
		clear(o.queue[len(kept):])
		o.queue, o.frames = kept, 0
		o.recovering, p.recovery = true, true
		p.data = snapshot()
	}
	if len(o.queue) == cap(o.queue) {
		return false
	}
	if p.arena {
		o.frames++
	}
	o.closed = p.terminal
	o.queue = append(o.queue, p)
	select {
	case o.ready <- struct{}{}:
	default:
	}
	return true
}

func (o *outbox) pop() (packet, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.queue) == 0 {
		return packet{}, false
	}
	p := o.queue[0]
	if p.arena {
		o.frames--
	}
	if p.recovery {
		o.recovering = false
	}
	copy(o.queue, o.queue[1:])
	o.queue[len(o.queue)-1] = packet{}
	o.queue = o.queue[:len(o.queue)-1]
	return p, true
}
