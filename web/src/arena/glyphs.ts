import { colors } from '../palette';
import { Effect, type Pickup } from '../wire/arena_pb';
import type { Shapes } from './geometry';

// Stroke coordinates are relative to the center of the pickup.
export const glyphs: Partial<Record<Effect, readonly (readonly number[])[]>> = {
  [Effect.LARGER]: [[-5, 0, 5, 0], [0, -5, 0, 5]],
  [Effect.SMALLER]: [[-5, 0, 5, 0]],
  [Effect.REVERSE]: [
    [-5, -2, 5, -2, 2, -5], [5, 2, -5, 2, -2, 5],
  ],
  [Effect.SHIELD]: [[0, -6, 5, -4, 4, 2, 0, 6, -4, 2, -5, -4, 0, -6]],
  [Effect.OPEN]: [
    [-5, -2, -5, -5, -2, -5], [2, -5, 5, -5, 5, -2],
    [5, 2, 5, 5, 2, 5], [-2, 5, -5, 5, -5, 2],
  ],
  [Effect.FASTER]: [[-5, -4, -1, 0, -5, 4], [1, -4, 5, 0, 1, 4]],
  [Effect.SLOWER]: [[-4, -5, 4, -5, -4, 5, 4, 5, -4, -5]],
  [Effect.GAPS]: [[-6, 0, -5, 0], [-1, 0, 1, 0], [5, 0, 6, 0]],
  [Effect.CLEAR]: [
    [-6, 1, 1, -6, 6, -1, 0, 5, -2, 5, -6, 1], [-3, -2, 2, 3], [0, 5, 5, 5],
  ],
};

// Rounded, tabular digits, centered on x and measured down from the top.
const digits = [
  [-3, 3, -2, 1, 0, 0, 2, 1, 3, 3, 3, 7, 2, 9, 0, 10, -2, 9, -3, 7, -3, 3],
  [-2, 2, 0, 0, 0, 10, -2, 10, 2, 10],
  [-3, 2, -2, 0.5, 0, 0, 2, 0.5, 3, 2, 3, 3, 2, 5, -3, 10, 3, 10],
  [-3, 1, 0, 0, 2, 0.5, 3, 2, 2, 4, 0, 5, 2, 5.5, 3, 7, 2, 9.5, 0, 10, -3, 9],
  [2, 10, 2, 0, -3, 7, 3, 7],
  [3, 0, -2, 0, -3, 5, 0, 4, 2, 4.5, 3, 6, 3, 8, 2, 9.5, 0, 10, -3, 9],
  [2, 0, 0, 0, -2, 2, -3, 5, -3, 8, -2, 9.5, 0, 10, 2, 9.5, 3, 8, 3, 6, 2, 4.5, 0, 4, -3, 5],
  [-3, 0, 3, 0, -1, 10],
  [0, 5, -2, 4, -3, 2, -2, 0.5, 0, 0, 2, 0.5, 3, 2, 2, 4, 0, 5, -2, 6, -3, 8, -2, 9.5, 0, 10, 2, 9.5, 3, 8, 2, 6, 0, 5],
  [-2, 10, 0, 10, 2, 8, 3, 5, 3, 2, 2, 0.5, 0, 0, -2, 0.5, -3, 2, -3, 4, -2, 5.5, 0, 6, 3, 5],
];

function stroke(batch: Shapes, path: readonly number[], x: number, y: number, unit: number, radius: number, color: number) {
  for (let i = 2; i < path.length; i += 2) {
    batch.line(x + path[i - 2] * unit, y + path[i - 1] * unit,
      x + path[i] * unit, y + path[i + 1] * unit, radius, color);
  }
}

export function pickup(batch: Shapes, item: Pickup, pixel: number) {
  const { x, y, radius } = item;
  const edge = Math.min(radius * 0.18, Math.max(radius * 0.085, pixel));
  batch.disk(x, y, radius, 0);
  batch.disk(x, y, radius - edge, colors.length + item.target);
  const paths = glyphs[item.effect]!;
  for (let i = 0; i < paths.length; i++) {
    stroke(batch, paths[i], x, y, radius / 11, radius * 0.103, 0);
  }
}

export function score(batch: Shapes, x: number, y: number, radius: number, points: number, color: number, unit: number) {
  let divisor = 1;
  let half = 4 * unit;
  while (points >= divisor * 10) {
    half += 4.5 * unit;
    divisor *= 10;
  }
  const right = Math.max(half, Math.min(1 - half, x)) + half - 4 * unit;
  const below = y + radius + unit * 4;
  const top = below + unit * 12 <= 1 ? below : y - radius - unit * 14;
  for (let offset = 0; divisor >= 1; offset += 9 * unit, divisor /= 10) {
    stroke(batch, digits[points % 10], right - offset, top, unit, unit * 0.85, color);
    points = Math.floor(points / 10);
  }
}
