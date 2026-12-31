import { create } from '@bufbuild/protobuf';
import { Arena } from './arena/arena';
import { colors, targets } from './palette';
import {
  Effect, FrameSchema, Phase, PickupSchema, RoomStateSchema,
  SegmentSchema, SnakeSchema, Target, type Frame,
} from './wire/arena_pb';

type Pose = { x: number; y: number; angle: number };

// A deterministic display workload, independent of server timing and game outcomes.
function pose(index: number, step: number): Pose {
  const angle = index * Math.PI / 4 + step / 150;
  const radius = 0.26 + 0.17 * Math.cos(step / 260 + index * 2);
  return { x: 0.5 + radius * Math.cos(angle), y: 0.5 + radius * Math.sin(angle), angle: angle + Math.PI / 2 };
}

function replay(step: number, previous: number): Frame {
  const frame = create(FrameSchema, { round: 1, tick: 2 * step, replace: !previous });
  for (let i = 0; i < 8; i++) {
    const head = pose(i, step);
    frame.snakes.push(createSnake(i, step, head));
    let last = pose(i, previous);
    for (let n = previous + 1; n <= step; n++) {
      const next = pose(i, n);
      if ((n + i * 19) % 147 > 16) {
        frame.trails.push(create(SegmentSchema, {
          color: i + 1, x: last.x, y: last.y, endX: next.x, endY: next.y, radius: .005,
        }));
      }
      last = next;
    }
  }
  for (let i = 0; i < 9; i++) {
    frame.pickups.push(create(PickupSchema, {
      x: .1 + .1 * i, y: i % 2 ? .18 : .82, radius: .02,
      effect: i + 1, target: i % 3, remaining: 1800 - step % 1800,
    }));
  }
  return frame;
}

function createSnake(i: number, step: number, head: Pose) {
  return create(SnakeSchema, {
    ...head, player: i + 1, speed: .125, radius: .005, turn: .4,
    timers: [
      { effect: Effect.FASTER, target: Target.PERSONAL, duration: 960, remaining: 960 - step * 2 % 960 },
      { effect: Effect.SLOWER, target: Target.OPPONENTS, duration: 960, remaining: 960 - (step * 2 + 320) % 960 },
      { effect: Effect.GAPS, target: Target.GLOBAL, duration: 960, remaining: 960 - (step * 2 + 640) % 960 },
    ],
  });
}

export function run(target: HTMLElement) {
  const canvas = document.createElement('canvas');
  canvas.style.cssText = 'display:block;width:100vmin;height:100vmin;margin:auto';
  canvas.setAttribute('aria-label', 'Eight-snake replay');
  const start = document.createElement('button');
  start.textContent = 'Start 60 s display test';
  start.className = 'primary';
  const panel = document.createElement('div');
  panel.style.cssText = 'position:fixed;inset:auto 0 1rem;margin:auto;text-align:center;width:fit-content;max-width:100%;background:#101117f5;padding:1rem;border-radius:1rem';
  const status = document.createElement('p');
  const preview = document.createElement('div');
  preview.style.cssText = 'display:flex;gap:min(.45rem,1.3vw);justify-content:center;align-items:center';
  for (const [i, color] of [...colors.slice(1), ...targets].entries()) {
    const dot = document.createElement('span');
    dot.style.cssText = `width:1.5rem;height:1.5rem;border-radius:50%;background:${color};${i > 7 ? 'border:2px solid white;' : ''}${i === 8 ? 'margin-left:.5rem' : ''}`;
    preview.append(dot);
  }
  panel.append(preview, status, start);
  target.append(canvas, panel);
  const arena = new Arena();
  arena.mount(canvas);
  function reset() {
    arena.clear();
    arena.update(create(RoomStateSchema, {
      round: 1, phase: Phase.LIVE, settings: { values: { turn: 180, diameter: 1 } },
      players: colors.slice(1).map((_, i) => ({ id: i + 1, device: i + 1, color: i + 1, alive: true })),
    }), 9);
    arena.frame(replay(300, 0));
  }
  reset();
  status.textContent = 'Use a physical device. Keep this tab visible.';
  start.onclick = () => {
    reset();
    panel.hidden = true;
    let frames = 0;
    let previous = 300;
    let begin = 0;
    let interrupted = false;
    const visibility = () => { if (document.hidden) interrupted = true; };
    document.addEventListener('visibilitychange', visibility);
    function measure(now: number) {
      if (!begin) begin = now;
      const elapsed = now - begin;
      if (elapsed < 60_000 && !interrupted) {
        const step = 300 + Math.floor(elapsed * .06);
        if (step > previous) {
          arena.frame(replay(step, previous));
          previous = step;
        }
        frames++;
        requestAnimationFrame(measure);
        return;
      }
      document.removeEventListener('visibilitychange', visibility);
      status.textContent = interrupted ? 'Interrupted. Keep the tab visible.' :
        `${(frames * 1000 / elapsed).toFixed(1)} FPS · ${screen.width} × ${screen.height} at ${devicePixelRatio}× · ${navigator.userAgent}`;
      panel.hidden = false;
    }
    requestAnimationFrame(measure);
  };
}
