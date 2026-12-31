import { Mode, Phase, type Frame, type Pickup, type Player, type RoomState, type Snake } from '../wire/arena_pb';
import { Shapes } from './geometry';
import { pickup, score } from './glyphs';
import { Motion } from './motion';

class Head extends Motion {
  player?: Player;
  rate = 0;
}

export class ArenaModel {
  readonly trails = new Shapes();
  trailEpoch = 0;
  controller = false;
  private heads = new Map<number, Head>();
  private round = -1;
  private tick = -1;
  private phase?: Phase;
  private paused = false;
  private active = true;
  private open = false;
  private poses: Snake[] = [];
  private items: Pickup[] = [];

  private reset(round: number) {
    this.round = round;
    this.tick = -1;
    this.trails.length = 0;
    this.trailEpoch++;
    this.poses = [];
    this.items = [];
    this.heads.clear();
    this.open = false;
  }

  private head(id: number) {
    let head = this.heads.get(id);
    if (!head) {
      head = new Head();
      this.heads.set(id, head);
    }
    return head;
  }

  updateRoom(room: RoomState, device: number) {
    this.controller = room.devices.find(d => d.id === device)?.mode === Mode.CONTROLLER;
    const paused = room.paused || room.resumeSeconds > 0;
    const restart = room.phase === Phase.WARMUP && this.phase !== undefined && this.phase !== Phase.WARMUP;
    const idle = room.phase === Phase.LOBBY || this.controller;
    if (room.round !== this.round || restart || idle && this.tick >= 0) this.reset(room.round);
    this.phase = room.phase;
    this.active = this.phase === Phase.WARMUP || this.phase === Phase.LIVE || this.phase === Phase.RESULT;
    if (paused && !this.paused) {
      for (const head of this.heads.values()) head.stop();
    }
    this.paused = paused;
    if (idle) return;
    for (const head of this.heads.values()) head.player = undefined;
    for (const player of room.players) {
      if (!player.alive) continue;
      const head = this.head(player.id);
      head.player = player;
      head.rate = player.device === device ? room.settings!.values.turn * Math.PI / 180 : 0;
    }
    for (const [id, head] of this.heads) {
      if (!head.player) this.heads.delete(id);
    }
  }

  input(player: number, left: boolean, right: boolean, seq: number) {
    const head = this.heads.get(player);
    if (this.active && head?.rate) head.input(left, right, seq, performance.now());
  }

  applyFrame(frame: Frame) {
    if (this.controller || this.phase === Phase.LOBBY || frame.round < this.round) return;
    if (frame.round !== this.round) this.reset(frame.round);
    if (!frame.replace && frame.tick <= this.tick) return;
    // A restart during warm-up keeps the round number and resets its tick.
    if (frame.tick < this.tick) {
      if (this.phase !== Phase.WARMUP) return;
      for (const head of this.heads.values()) head.stop();
    }
    if (frame.replace) {
      this.trails.length = 0;
      this.trailEpoch++;
    }
    this.trails.append(frame.trails);
    this.tick = frame.tick;
    this.open = frame.open;
    this.items = frame.pickups;
    this.poses = frame.snakes;
    const now = performance.now();
    for (let i = 0; i < this.poses.length; i++) {
      const snake = this.poses[i];
      // An elimination or removal can reach the room before the next pose.
      const head = this.phase === undefined ? this.head(snake.player) : this.heads.get(snake.player);
      if (head) head.confirm(snake, now, head.rate, this.open || this.phase === Phase.WARMUP, frame.replace || this.paused);
    }
  }

  compose(batch: Shapes, now: number, css: number, pixel: number) {
    const warmup = this.phase === Phase.WARMUP;
    const wrap = this.open || warmup;
    const width = Math.max(1.6 * css, 0.0019);
    for (let i = 0; i < this.items.length; i++) pickup(batch, this.items[i], pixel);
    for (let i = 0; i < this.poses.length; i++) {
      const snake = this.poses[i];
      const head = this.heads.get(snake.player);
      if (!head) continue;
      if (this.active && !this.paused) head.project(now, head.rate, wrap);
      else {
        head.x = snake.x;
        head.y = snake.y;
      }
      for (let j = 0; j < snake.timers.length; j++) {
        const timer = snake.timers[j];
        batch.ring(head.x, head.y, snake.radius + (j + 1) * width * 1.8,
          width / 2, timer.target, timer.remaining / timer.duration);
      }
    }
    for (let i = 0; i < this.poses.length; i++) {
      const snake = this.poses[i];
      const head = this.heads.get(snake.player);
      if (!head) continue;
      batch.disk(head.x, head.y, snake.radius, 0);
      if (warmup && head.player) {
        score(batch, head.x, head.y, snake.radius, head.player.score, head.player.color, Math.max(1.2 * css, 0.0015));
      }
    }
    if (!wrap) {
      const edge = css / 2;
      batch.line(0, edge, 1, edge, edge, 0);
      batch.line(0, 1 - edge, 1, 1 - edge, edge, 0);
      batch.line(edge, 0, edge, 1, edge, 0);
      batch.line(1 - edge, 0, 1 - edge, 1, edge, 0);
    }
  }
}
