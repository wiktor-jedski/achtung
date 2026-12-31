import { colors, targets } from '../palette';
import type { Segment } from '../wire/arena_pb';

// One shader draws segments, disks (equal ends) and arcs (positive sweep).
export const stride = 7;
export const swatches = colors.concat(targets);

export class Shapes {
  data = new Float32Array(0);
  length = 0;

  private reserve(size: number) {
    if (size <= this.data.length) return;
    const next = new Float32Array(Math.max(512 * stride, size, this.data.length * 2));
    if (this.length) next.set(this.data);
    this.data = next;
  }

  line(x: number, y: number, endX: number, endY: number, radius: number, color: number, sweep = 0) {
    const i = this.length;
    this.reserve(i + stride);
    this.length += stride;
    const a = this.data;
    a[i] = x;
    a[i + 1] = y;
    a[i + 2] = endX;
    a[i + 3] = endY;
    a[i + 4] = radius;
    a[i + 5] = color;
    a[i + 6] = sweep;
  }

  disk(x: number, y: number, radius: number, color: number) {
    this.line(x, y, x, y, radius, color);
  }

  ring(x: number, y: number, radius: number, halfWidth: number, target: number, fraction: number) {
    if (fraction > 0) this.line(x, y, radius, 0, halfWidth, colors.length + target, fraction);
  }

  append(trails: Segment[]) {
    this.reserve(this.length + trails.length * stride);
    for (let i = 0; i < trails.length; i++) {
      const s = trails[i];
      this.line(s.x, s.y, s.endX, s.endY, s.radius, s.color);
    }
  }
}
