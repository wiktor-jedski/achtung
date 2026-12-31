import { test, expect } from './fixtures';
import { colors, targets } from '../web/src/palette';

function luminance(color: string) {
  const [r, g, b] = color.slice(1).match(/../g)!.map(hex => {
    const c = parseInt(hex, 16) / 255;
    return c <= .04045 ? c / 12.92 : ((c + .055) / 1.055) ** 2.4;
  });
  return .2126 * r + .7152 * g + .0722 * b;
}

test('all player text and pickup symbols meet their contrast targets on the rendered replay', async ({ page, origin }) => {
  await page.goto(origin + '/benchmark');
  await expect(page.getByRole('button', { name: 'Start 60 s display test' })).toBeVisible();
  const swatches = await page.locator('#app span').evaluateAll(elements => elements.map(el => getComputedStyle(el).backgroundColor));
  expect(new Set(swatches).size).toBe(11);
  for (const color of colors.slice(1)) expect((luminance(color) + .05) / .05).toBeGreaterThanOrEqual(4.5);
  for (const color of targets) expect(1.05 / (luminance(color) + .05)).toBeGreaterThanOrEqual(3);
  const canvas = page.getByLabel('Eight-snake replay');
  const size = await canvas.boundingBox();
  expect(size?.width).toBe(900);
  expect(size?.height).toBe(900);
  for (const width of [1440, 720]) {
    await page.setViewportSize({ width, height: 900 });
    const pixels = await page.evaluate(async () => {
      await new Promise(requestAnimationFrame);
      await new Promise(requestAnimationFrame);
      const canvas = document.querySelector('canvas')!;
      const { width, height } = canvas;
      const ctx = new OffscreenCanvas(width, height).getContext('2d')!;
      ctx.drawImage(canvas, 0, 0);
      const data = ctx.getImageData(0, 0, width, height).data;
      const counts: Record<number, number> = {};
      for (let i = 0; i < data.length; i += 4) {
        const color = data[i] * 65536 + data[i + 1] * 256 + data[i + 2];
        counts[color] = (counts[color] ?? 0) + 1;
      }
      return counts;
    });
    for (const color of colors.slice(1)) {
      expect(pixels[parseInt(color.slice(1), 16)] ?? 0, `Visible trail ${color}`).toBeGreaterThan(300);
    }
  }
});

test('the local home demo moves and honors changes to reduced motion', async ({ page, origin }) => {
  const sockets: string[] = [];
  page.on('websocket', socket => sockets.push(socket.url()));
  await page.clock.install({ time: 1_000_000 });
  await page.clock.pauseAt(1_010_000);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.goto(origin);
  const scene = page.locator('main canvas');
  const still = await scene.screenshot();
  await page.clock.runFor(300);
  expect((await scene.screenshot()).equals(still)).toBe(true);
  await page.clock.resume();
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await expect.poll(async () => (await scene.screenshot()).equals(still)).toBe(false);
  expect(sockets).toEqual([]);
});

test('cold entry shows the pickup guide, fits the transfer budget and serves notices locally', async ({ page, origin }) => {
  const external: string[] = [];
  page.on('request', request => { if (!request.url().startsWith(origin + '/')) external.push(request.url()); });
  await page.goto(origin, { waitUntil: 'networkidle' });
  await expect(page).toHaveTitle('Achtung, der Klon!');
  await expect(page.getByRole('heading', { name: 'Achtung, der Klon!', exact: true })).toBeVisible();
  const help = page.getByRole('dialog', { name: 'How to play' });
  await expect(help).toBeHidden();
  await page.getByRole('button', { name: 'How to play', exact: true }).click();
  await expect(help).toBeVisible();
  const legend = help.getByRole('list', { name: 'Pickup targets' });
  for (const label of ['Self', 'Others', 'All']) await expect(legend.getByText(label, { exact: true })).toBeVisible();
  const pickups = help.getByRole('list', { name: 'Pickup effects' });
  const effects = [
    'Grow larger', 'Grow smaller', 'Reverse controls', 'Become invulnerable',
    'Open borders', 'Speed up', 'Slow down', 'Leave more gaps', 'Clear all trails',
  ];
  for (const label of effects) {
    const item = pickups.getByRole('listitem').filter({ hasText: label });
    await expect(item).toHaveText(label);
    await expect(item.locator('svg')).toBeVisible();
  }
  await help.getByRole('button', { name: 'Close', exact: true }).click();
  await expect(help).toBeHidden();
  await expect(page.getByRole('button', { name: 'How to play' })).toBeFocused();
  const transfer = await page.evaluate(() => {
    const resources = [...performance.getEntriesByType('navigation'), ...performance.getEntriesByType('resource')] as PerformanceResourceTiming[];
    return {
      bytes: resources.reduce((n, r) => n + r.transferSize, 0),
      compressed: resources.some(r => r.name.endsWith('.js') && r.encodedBodySize < r.decodedBodySize),
      font: document.fonts.check('16px "Inter Variable"'),
    };
  });
  expect(transfer.compressed).toBe(true);
  expect(transfer.font).toBe(true);
  expect(transfer.bytes).toBeLessThan(500 * 1024);
  expect(external).toEqual([]);
  const notices = await (await page.request.get(origin + '/licenses')).text();
  for (const name of ['ISC License', 'Feather', 'MIT License', 'SIL OPEN FONT LICENSE']) expect(notices).toContain(name);
});
