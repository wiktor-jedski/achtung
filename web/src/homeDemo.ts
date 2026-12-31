import { colors } from './palette';

// Positions are in trail diameters. Headings are fractions of a full turn.
const starts = [
  [.18, 0, .20, 1], [.72, 0, .29, 4], [1, .26, .46, 7], [1, .73, .55, 3],
  [.67, 1, .73, 8], [.12, 1, .79, 2], [.04, .50, -.04, 6],
];
const tickMs = 1000 / 60;
const travel = .15;
const turn = Math.PI / 90;
const sampleTicks = 2;
const neck = 2 * Math.ceil(1 / (sampleTicks * travel));
const probeTicks = 6;
const probes = 8;

function race(width: number, height: number, seed: number, fadeIn = false) {
  function random() {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
    return seed / 4294967296;
  }

  const snakes = starts.map(([u, v, heading, color]) => {
    const x = u * width, y = v * height;
    const path = new Path2D();
    path.moveTo(x, y);
    return { x, y, angle: heading * 2 * Math.PI, color: colors[color], path,
      ink: [] as number[], gap: Math.floor(random() * 200), turn: 0, decide: 12 + random() * 28, hit: 0 };
  });
  type Snake = typeof snakes[number];
  let tick = 0, remaining = snakes.length, end = 60 * 18;

  function blocked(snake: Snake, x: number, y: number) {
    if (x < 0 || y < 0 || x > width || y > height) return true;
    for (const other of snakes) {
      // Ignore the last diameter of the snake's own neck.
      const ink = other.ink;
      const limit = ink.length - (other === snake ? neck : 0);
      for (let i = 0; i < limit; i += 2) {
        if ((x - ink[i]) ** 2 + (y - ink[i + 1]) ** 2 <= 1) return true;
      }
    }
    return false;
  }

  function meetsHead(s: Snake) {
    for (const other of snakes) {
      if (other === s || other.hit && other.hit !== tick) continue;
      if ((s.x - other.x) ** 2 + (s.y - other.y) ** 2 <= 1) return true;
    }
    return false;
  }

  // Probe the three possible turns. Bots see existing trails, not future moves.
  function clearance(s: Snake, direction: number) {
    let x = s.x, y = s.y;
    for (let i = 0; i < probes; i++) {
      const angle = s.angle + ((i + .5) * probeTicks + .5) * turn * direction;
      x += Math.cos(angle) * travel * probeTicks;
      y += Math.sin(angle) * travel * probeTicks;
      if (blocked(s, x, y)) return i;
    }
    return probes;
  }

  function steer(s: Snake) {
    if (tick >= s.decide) {
      s.turn = random() < .4 ? 0 : random() < .5 ? -1 : 1;
      s.decide = tick + 22 + random() * 33;
    }
    const preferred = s.turn;
    let best = clearance(s, preferred);
    for (let direction = -1; direction <= 1 && best < probes; direction++) {
      if (direction === preferred) continue;
      const distance = clearance(s, direction);
      if (distance > best) {
        s.turn = direction;
        best = distance;
      }
    }
  }

  function step() {
    tick++;
    for (const s of snakes) {
      if (s.hit) continue;
      if (tick % 12 === 0) steer(s);
      s.angle += s.turn * turn;
      s.x += Math.cos(s.angle) * travel;
      s.y += Math.sin(s.angle) * travel;
      if ((tick + s.gap) % 200 < 20) {
        s.path.moveTo(s.x, s.y);
      } else {
        s.path.lineTo(s.x, s.y);
        if (tick % sampleTicks === 0) s.ink.push(s.x, s.y);
      }
    }

    // Resolve contacts after all heads move. Old trails remain lethal.
    for (const s of snakes) {
      if (s.hit) continue;
      if (blocked(s, s.x, s.y) || meetsHead(s)) {
        s.hit = tick;
        if (--remaining === 1) end = Math.min(end, tick + 80);
      }
    }
  }

  // Open mid-round, including on the still frame for reduced motion.
  while (tick < 165 && remaining > 4) step();
  const start = fadeIn ? tick : tick - 30;
  return {
    advance() { step(); return tick >= end; },
    draw(ctx: CanvasRenderingContext2D, still = false) {
      const opacity = still ? 1 : Math.min(1, (end - tick) / 30, (tick - start) / 30);
      ctx.clearRect(0, 0, width, height);
      ctx.globalAlpha = opacity;
      ctx.lineWidth = 1;
      for (const s of snakes) {
        ctx.strokeStyle = s.color;
        ctx.stroke(s.path);
      }
      for (const s of snakes) {
        if (!s.hit) {
          ctx.beginPath();
          ctx.arc(s.x, s.y, .54, 0, 2 * Math.PI);
          ctx.fill();
        } else if (tick - s.hit < 24) {
          const age = (tick - s.hit) / 24;
          ctx.globalAlpha = opacity * (1 - age);
          ctx.strokeStyle = s.color;
          ctx.lineWidth = .16;
          ctx.beginPath();
          ctx.arc(s.x, s.y, .55 + 1.6 * age, 0, 2 * Math.PI);
          ctx.stroke();
          ctx.globalAlpha = opacity;
        }
      }
    },
  };
}

export function homeDemo(canvas: HTMLCanvasElement) {
  const ctx = canvas.getContext('2d')!;
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  let round: ReturnType<typeof race>;
  let width = 0, height = 0, seed = 1, frame = 0, last = 0;

  function animate(now: number) {
    last = Math.max(last, now - 100);
    if (now - last >= tickMs) {
      do {
        if (round.advance()) round = race(width, height, ++seed, true);
        last += tickMs;
      } while (now - last >= tickMs);
      round.draw(ctx);
    }
    frame = requestAnimationFrame(animate);
  }

  function playback() {
    cancelAnimationFrame(frame);
    if (document.hidden || !width) return;
    round.draw(ctx, reduced.matches);
    if (reduced.matches) return;
    last = performance.now();
    frame = requestAnimationFrame(animate);
  }

  const observer = new ResizeObserver(([entry]) => {
    const ratio = Math.min(devicePixelRatio, 2);
    const w = canvas.width = Math.round(entry.contentRect.width * ratio);
    const h = canvas.height = Math.round(entry.contentRect.height * ratio);
    if (w && h) {
      const unit = Math.sqrt(w * h) / 46;
      width = Math.min(w, h) / unit;
      height = Math.max(w, h) / unit;
      if (w > h) ctx.setTransform(0, unit, -unit, 0, w, 0);
      else ctx.setTransform(unit, 0, 0, unit, 0, 0);
      ctx.lineCap = ctx.lineJoin = 'round';
      ctx.fillStyle = colors[0];
      round = race(width, height, seed);
    } else width = 0;
    playback();
  });
  observer.observe(canvas);
  reduced.addEventListener('change', playback);
  document.addEventListener('visibilitychange', playback);
  return () => {
    observer.disconnect();
    cancelAnimationFrame(frame);
    reduced.removeEventListener('change', playback);
    document.removeEventListener('visibilitychange', playback);
  };
}
