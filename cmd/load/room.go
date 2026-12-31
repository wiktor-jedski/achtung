package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/wiktor-jedski/achtung/internal/wire"
)

func closeRoom(group []client) {
	host := &group[0]
	if host.room.Load() != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = host.write(ctx, &wire.Command{Action: wire.Action_CLOSE})
		cancel()
	}
	for i := range group {
		if group[i].conn != nil {
			group[i].conn.CloseNow()
		}
	}
}

// One writer per room keeps setup order and steering scripts repeatable.
// Each participant has an independent socket and continuously running reader.
func (w *workload) play(room int, group []client) error {
	host := &group[0]
	players := group[:w.players]
	for i := range group {
		if err := w.join(&group[i], room, i, host.room.Load().GetCode()); err != nil {
			return fmt.Errorf("device %d: %w", i+1, err)
		}
	}
	if err := w.confirm(players); err != nil {
		return err
	}
	select {
	case w.ready <- struct{}{}:
	case <-w.ctx.Done():
		return context.Cause(w.ctx)
	}
	select {
	case <-w.start:
	case <-w.ctx.Done():
		return context.Cause(w.ctx)
	}
	if _, err := host.request(w.ctx, &wire.Command{Action: wire.Action_START}); err != nil {
		return err
	}

	// A fixed script per roster slot works with any server-assigned room seed.
	rng := rand.New(rand.NewPCG(1, 2))
	pulse := time.NewTicker(time.Second / 4)
	defer pulse.Stop()
	if err := steerAll(w.ctx, players, rng); err != nil {
		return err
	}
	for {
		select {
		case <-w.ctx.Done():
			return context.Cause(w.ctx)
		case <-host.changed:
			if host.room.Load().Phase != wire.Phase_FINAL {
				continue
			}
			if _, err := host.request(w.ctx, &wire.Command{Action: wire.Action_RESET}); err != nil {
				return err
			}
			if err := w.confirm(players); err != nil {
				return err
			}
			if _, err := host.request(w.ctx, &wire.Command{Action: wire.Action_START}); err != nil {
				return err
			}
			host.rematches.Add(1)
		case <-pulse.C:
			if err := steerAll(w.ctx, players, rng); err != nil {
				return err
			}
		}
	}
}

func steerAll(ctx context.Context, players []client, rng *rand.Rand) error {
	for i := range players {
		p := &players[i]
		// Pick one of the two states different from the current state.
		p.turn = (p.turn + 1 + rng.IntN(2)) % 3
		if err := p.steer(ctx, p.turn == 1, p.turn == 2); err != nil {
			return fmt.Errorf("player %d: %w", i+1, err)
		}
		p.inputs.Add(1)
	}
	return nil
}

func (w *workload) confirm(players []client) error {
	for i := range players {
		p := &players[i]
		if err := p.steer(w.ctx, true, true); err != nil {
			return err
		}
		if err := p.steer(w.ctx, false, false); err != nil {
			return err
		}
		p.turn = 0
	}
	host := &players[0]
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for {
		state := host.room.Load()
		ready := 0
		for _, p := range state.Players {
			if p.Ready {
				ready++
			}
		}
		if state.Phase == wire.Phase_LOBBY && ready == len(players) {
			return nil
		}
		select {
		case <-w.ctx.Done():
			return context.Cause(w.ctx)
		case <-deadline.C:
			return errors.New("player confirmation timed out")
		case <-host.changed:
		}
	}
}
