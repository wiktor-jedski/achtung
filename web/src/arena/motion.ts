import type { Snake } from '../wire/arena_pb';

const tickMs = 1000 / 120;
const remoteLimit = 50;
const localLimit = 120;

type Control = { seq: number; time: number; direction: number };

// Only the visual center can be predicted. Width, effects and life always
// come from the server. The confirmed pose is the replay checkpoint.
export class Motion {
  private controls: Control[] = [];
  private lead = 2 * tickMs;
  private confirmed?: Snake;
  private received = 0;
  private errorX = 0;
  private errorY = 0;
  private angle = 0;
  x = 0;
  y = 0;

  input(left: boolean, right: boolean, seq: number, time: number) {
    const queue = this.controls;
    if (queue.length && seq <= queue[queue.length - 1].seq) return;
    queue.push({ seq, time, direction: Number(right) - Number(left) });
  }

  stop() {
    this.controls.length = 0;
    this.confirmed = undefined;
  }

  confirm(snake: Snake, now: number, rate: number, wrap: boolean, snap: boolean) {
    const reconcile = !snap && this.confirmed !== undefined;
    if (reconcile) this.project(now, rate, wrap);
    const oldX = this.x;
    const oldY = this.y;
    this.confirmed = snake;
    this.received = now;
    this.errorX = this.errorY = 0;

    const queue = this.controls;
    let applied = 0;
    while (applied < queue.length && queue[applied].seq <= snake.ack) applied++;
    if (applied) {
      const delay = Math.min(localLimit, now - queue[applied - 1].time);
      this.lead += (delay - this.lead) * 0.25;
      queue.copyWithin(0, applied);
      queue.length -= applied;
    }
    if (!reconcile) return;
    this.project(now, rate, wrap);
    const dx = oldX - this.x;
    const dy = oldY - this.y;
    // Never smooth a wrap or a correction of more than a few head widths.
    const limit = Math.max(0.012, snake.radius * 5);
    if (dx * dx + dy * dy < limit * limit) {
      this.errorX = dx;
      this.errorY = dy;
    }
  }

  project(now: number, rate: number, wrap: boolean) {
    const s = this.confirmed;
    if (!s) return; // Hold the paused pose until the first resumed step.
    const local = rate !== 0;
    const age = Math.max(0, Math.min(now - this.received, local ? localLimit : remoteLimit));
    const end = this.received + age;
    let start = this.received - (local ? this.lead : 0);
    let omega = s.turn;
    this.x = s.x;
    this.y = s.y;
    this.angle = s.angle;
    // A delayed acknowledgement can leave commands older than the estimated
    // lead. Rewind the confirmed arc before replay, without adding travel.
    const queue = this.controls;
    if (queue.length && queue[0].time < start) {
      const rewind = Math.min(localLimit, start - queue[0].time);
      this.advance(rewind, -s.speed, -omega);
      start -= rewind;
    }
    for (let i = 0; i < queue.length; i++) {
      const command = queue[i];
      const previous = queue[i - 1];
      // A press and release between steps still turn for one tick.
      const time = !command.direction && previous?.direction
        ? Math.max(command.time, previous.time + tickMs) : command.time;
      if (time > end) break;
      if (time > start) {
        this.advance(time - start, s.speed, omega);
        start = time;
      }
      omega = command.direction * (s.reversed ? -rate : rate);
    }
    this.advance(end - start, s.speed, omega);
    const ease = Math.max(0, 1 - age / remoteLimit);
    this.x += this.errorX * ease;
    this.y += this.errorY * ease;
    if (wrap || s.protected) {
      this.x -= Math.floor(this.x);
      this.y -= Math.floor(this.y);
    } else {
      this.x = Math.min(1, Math.max(0, this.x));
      this.y = Math.min(1, Math.max(0, this.y));
    }
  }

  private advance(ms: number, speed: number, omega: number) {
    while (ms > 0) {
      const step = omega ? Math.min(ms, tickMs) : ms;
      const dt = step / 1000;
      if (speed >= 0) this.angle += omega * dt;
      this.x += Math.cos(this.angle) * speed * dt;
      this.y += Math.sin(this.angle) * speed * dt;
      if (speed < 0) this.angle += omega * dt;
      ms -= step;
    }
  }
}
