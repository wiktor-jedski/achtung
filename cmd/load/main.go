// Command load runs the external REQ-036 workload against an explicit WebSocket URL.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

type config struct {
	endpoint                   string
	rooms, players, spectators int
	warmup, duration           time.Duration
}

func main() {
	var cfg config
	flag.StringVar(&cfg.endpoint, "endpoint", "", "required ws:// or wss:// URL including /ws (no default)")
	flag.IntVar(&cfg.rooms, "rooms", 5, "concurrent rooms (1-5)")
	flag.IntVar(&cfg.players, "players", 8, "keyboard players per room (2-8), four changes/s each")
	flag.IntVar(&cfg.spectators, "spectators", 8, "spectators per room (0-8)")
	flag.DurationVar(&cfg.warmup, "warmup", 30*time.Second, "pre-run time with active clients")
	flag.DurationVar(&cfg.duration, "duration", 10*time.Minute, "measurement time")
	flag.Parse()
	u, err := url.Parse(cfg.endpoint)
	switch {
	case err != nil || u.Hostname() == "" || (u.Scheme != "ws" && u.Scheme != "wss") || u.User != nil:
		err = errors.New("--endpoint requires an explicit ws:// or wss:// URL")
	case cfg.rooms < 1 || cfg.rooms > 5:
		err = errors.New("--rooms must be 1-5")
	case cfg.players < 2 || cfg.players > 8:
		err = errors.New("--players must be 2-8")
	case cfg.spectators < 0 || cfg.spectators > 8:
		err = errors.New("--spectators must be 0-8")
	case cfg.warmup < 0 || cfg.duration <= 0:
		err = errors.New("--warmup must be nonnegative and --duration positive")
	case flag.NArg() != 0:
		err = errors.New("unexpected positional arguments")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "load:", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err = run(ctx, cfg)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "load failed:", err)
		os.Exit(1)
	}
}

type workload struct {
	config
	ctx          context.Context
	cancel       context.CancelCauseFunc
	workers      sync.WaitGroup
	ready, start chan struct{}
	clients      []client
}

func run(parent context.Context, cfg config) error {
	ctx, cancel := context.WithCancelCause(parent)
	size := cfg.players + cfg.spectators
	w := &workload{config: cfg, ctx: ctx, cancel: cancel, ready: make(chan struct{}), start: make(chan struct{}), clients: make([]client, cfg.rooms*size)}
	defer func() {
		cancel(nil)
		w.workers.Wait()
	}()
	for i := range cfg.rooms {
		group := w.clients[i*size : (i+1)*size]
		w.workers.Go(func() {
			if err := w.play(i+1, group); err != nil {
				cancel(fmt.Errorf("room %d: %w", i+1, err))
			}
			closeRoom(group)
		})
	}
	setup := time.NewTimer(30 * time.Second)
	defer setup.Stop()
	for range cfg.rooms {
		select {
		case <-w.ready:
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-setup.C:
			return errors.New("timed out waiting for all rooms to be ready")
		}
	}
	fmt.Printf("ready rooms=%d players=%d spectators=%d sockets=%d\n", cfg.rooms, cfg.rooms*cfg.players, cfg.rooms*cfg.spectators, len(w.clients))
	close(w.start)
	if cfg.warmup > 0 {
		if err := w.stage("warmup", cfg.warmup, false); err != nil {
			return err
		}
	}
	if err := w.stage("measurement", cfg.duration, true); err != nil {
		return err
	}
	fmt.Printf("active play verified on %d sockets\n", len(w.clients))
	return nil
}

func (w *workload) stage(name string, duration time.Duration, verify bool) error {
	start := time.Now()
	end := time.NewTimer(duration)
	defer end.Stop()
	report := time.NewTicker(10 * time.Second)
	defer report.Stop()
	base := make([]counts, len(w.clients))
	for i := range w.clients {
		base[i] = w.clients[i].counts()
	}
	fmt.Printf("%s started duration=%s\n", name, duration)
	for {
		var elapsed time.Duration
		finished := false
		select {
		case <-w.ctx.Done():
			return context.Cause(w.ctx)
		case t := <-report.C:
			elapsed = t.Sub(start)
		case <-end.C:
			finished = true
			elapsed = duration
		}
		var total counts
		for i := range w.clients {
			c := &w.clients[i]
			n := c.counts()
			total.updates += n.updates - base[i].updates
			total.inputs += n.inputs - base[i].inputs
			total.acks += n.acks - base[i].acks
			total.rematches += n.rematches - base[i].rematches
			if verify {
				size := w.players + w.spectators
				if n.updates == base[i].updates || time.Since(time.Unix(0, c.lastUpdate.Load())) > 2*time.Second {
					return fmt.Errorf("room %d device %d: no advancing arena stream", i/size+1, i%size+1)
				}
				if i%size < w.players && duration >= time.Second && n.inputs == base[i].inputs {
					return fmt.Errorf("room %d player %d: no steering traffic", i/size+1, i%size+1)
				}
			}
		}
		fmt.Printf("%s elapsed=%s updates=%d updates/s=%.1f inputs=%d inputs/player/s=%.2f acks=%d rematches=%d\n", name, elapsed.Round(time.Millisecond), total.updates, float64(total.updates)/elapsed.Seconds(), total.inputs, float64(total.inputs)/elapsed.Seconds()/float64(w.rooms*w.players), total.acks, total.rematches)
		if finished {
			return context.Cause(w.ctx)
		}
	}
}
