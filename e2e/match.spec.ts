import { chromium, type Page, type Locator, type CDPSession } from '@playwright/test';
import jsQR from 'jsqr';
import { test, expect } from './fixtures';
import { fromBinary } from '@bufbuild/protobuf';
import { Action, CommandSchema, EventSchema, type Frame } from '../web/src/wire/arena_pb';

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });

async function createRoom(page: Page, origin: string) {
  await page.goto(origin);
  await button(page, 'Create room').click();
  await button(page, 'Create room').click();
  await page.waitForURL(/\/r\/[A-HJ-NP-Z2-9]{6}$/);
  await expect(page.getByLabel('Invite link')).toHaveValue(page.url());
  return page.url();
}

async function joinRoom(page: Page, invite: string, role: string) {
  await page.goto(invite);
  await page.getByText(role, { exact: true }).click();
  await button(page, 'Join room').click();
  await expect(button(page, 'Leave room')).toBeVisible();
}

async function scanInvitation(page: Page) {
  const qr = page.getByRole('img', { name: /QR code to join/ });
  const image = await qr.evaluate(async (img: HTMLImageElement) => {
    await img.decode();
    const ctx = new OffscreenCanvas(256, 256).getContext('2d')!;
    ctx.fillStyle = 'white';
    ctx.fillRect(0, 0, 256, 256);
    ctx.drawImage(img, 0, 0, 256, 256);
    return Array.from(ctx.getImageData(0, 0, 256, 256).data);
  });
  const scan = jsQR(new Uint8ClampedArray(image), 256, 256);
  if (!scan) throw new Error('Unreadable invitation');
  expect(scan.data).toBe(page.url());
  return scan.data;
}
async function addPlayer(page: Page, name: string, left?: string, right?: string) {
  if (left && right) {
    await button(page, 'Bind keys').click();
    await page.keyboard.press(left);
    await page.keyboard.press(right);
  }
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill(name);
  await button(page, 'Add player').click();
  await expect(button(page, `Edit ${name}`)).toBeVisible();
}

async function ready(page: Page, left: string, right: string) {
  await page.keyboard.down(left);
  await page.keyboard.down(right);
  await page.keyboard.up(left);
  await page.keyboard.up(right);
}

async function configure(host: Page) {
  await button(host, 'Match settings').click();
  await host.getByLabel('Target score').fill('1');
  await host.getByLabel('Warm-up (s)').fill('1');
  await host.getByLabel('Crossing time (s)').fill('4');
  await host.getByLabel('Enable pickups').uncheck();
  await button(host, 'Apply settings').click();
  await expect(host.getByText(/First to 1, win by 1/)).toBeVisible();
}

type TouchPoint = { x: number; y: number; id: number };
async function center(pad: Locator, id: number): Promise<TouchPoint> {
  const box = await pad.boundingBox();
  if (!box) throw new Error('Missing touch zone');
  return { id, x: box.x + box.width / 2, y: box.y + box.height / 2 };
}
async function touch(session: CDPSession, type: 'touchStart' | 'touchMove' | 'touchEnd' | 'touchCancel', ...touchPoints: TouchPoint[]) {
  await session.send('Input.dispatchTouchEvent', { type, touchPoints });
}
async function readyPhone(page: Page, session: CDPSession) {
  const pads = page.getByRole('group', { name: 'Ready controls' });
  await pads.scrollIntoViewIfNeeded();
  const left = await center(button(page, 'Left'), 1);
  const right = await center(button(page, 'Right'), 2);
  await touch(session, 'touchStart', left, right);
  await touch(session, 'touchEnd');
  await expect(page.getByText(/is ready\./)).toBeVisible();
}

test('keyboard players rebind independently and a transferred host controls the room after reload', async ({ origin, page, browser }) => {
  const invite = await createRoom(page, origin);
  await addPlayer(page, 'Ari', 'a', 's');
  await button(page, 'Add another player').click();
  await button(page, 'Bind keys').click();
  await page.keyboard.press('a');
  await expect(page.getByRole('alert')).toContainText('in use');
  await page.keyboard.press('Escape');
  await addPlayer(page, 'Bo', 'ArrowLeft', 'ArrowRight');
  await button(page, 'Edit Ari').click();
  await button(page, 'Rebind keys').click();
  await page.keyboard.press('ControlLeft');
  await page.keyboard.press('Semicolon');
  await button(page, 'Save changes').click();
  await expect(button(page, 'Add another player')).toBeVisible();
  await ready(page, 'a', 's');
  await ready(page, 'ArrowLeft', 'ArrowRight');
  await expect(page.getByText('1 of 2 players ready.')).toBeVisible();
  await ready(page, 'ControlLeft', 'Semicolon');
  await expect(button(page, 'Start match')).toBeEnabled();
  await configure(page);
  await expect(button(page, 'Start match')).toBeDisabled();
  const display = await browser.newPage();
  try {
    await joinRoom(display, invite, 'Watch');
    await button(page, 'Devices').click();
    await button(page, 'Make host').click();
    await expect(button(display, 'Start match')).toBeVisible();
    await page.reload();
    await expect(button(page, 'Edit Ari')).toBeVisible();
    await expect(button(page, 'Start match')).not.toBeVisible();
    await button(display, 'Remove Ari').click();
    await expect(button(page, 'Edit Ari')).toHaveCount(0);
    await expect(button(page, 'Edit Bo')).toBeVisible();
    await button(display, 'Close room').click();
    await button(display, 'Confirm close').click();
    await expect(page).toHaveURL(origin + '/');
    await expect(page.getByRole('alert')).toContainText(/closed/i);
  } finally { await display.close(); }
});

test('two browsers finish the same match, carry controls to a rematch and start again', async ({ page, browser, origin }) => {
  const invite = await createRoom(page, origin);
  const remote = await browser.newPage();
  try {
    await joinRoom(remote, invite, 'Keyboard');
    await Promise.all([addPlayer(page, 'Ari', 'a', 's'), addPlayer(remote, 'Bo', 'j', 'k')]);
    await configure(page);
    await Promise.all([ready(page, 'a', 's'), ready(remote, 'j', 'k')]);
    await button(page, 'Start match').click();
    await expect(remote.getByLabel('Game arena')).toBeVisible();
    const board = page.getByLabel('Scoreboard');
    await expect(board).toContainText('Round 1');
    await expect(page.getByText('Final standings', { exact: true })).toBeVisible({ timeout: 15_000 });
    await expect(remote.getByRole('heading', { level: 1 })).toHaveText(await page.getByRole('heading', { level: 1 }).innerText());
    await expect.poll(() => remote.getByRole('list').innerText()).toBe(await page.getByRole('list').innerText());
    await expect(page.getByRole('listitem').first()).toContainText('1');
    await button(page, 'Rematch').click();
    await expect(button(page, 'Start match')).toBeDisabled();
    await expect(button(remote, 'Edit Bo')).toBeVisible();
    await Promise.all([ready(page, 'a', 's'), ready(remote, 'j', 'k')]);
    await button(page, 'Start match').click();
    await expect(board).toContainText('Round 1');
    await expect(board.getByRole('listitem').first()).toContainText('0');
    await expect(remote.getByLabel('Game arena')).toBeVisible();
  } finally { await remote.close(); }
});

test('during a delayed reply the local head turns and the remote head stops at 50 ms', async ({ page, browser, origin }) => {
  const snapshot = Promise.withResolvers<Frame>();
  await page.routeWebSocket('**/ws', client => {
    const server = client.connectToServer();
    let frozen = false;
    server.onMessage(data => {
      if (frozen) return;
      client.send(data);
      if (typeof data === 'string') return;
      const frame = fromBinary(EventSchema, data).frame;
      if (frame) { frozen = true; snapshot.resolve(frame); }
    });
  });
  const invite = await createRoom(page, origin);
  const remote = await browser.newPage();
  try {
    await joinRoom(remote, invite, 'Keyboard');
    await addPlayer(page, 'Local', 'a', 's');
    await addPlayer(remote, 'Remote', 'j', 'k');
    await button(page, 'Match settings').click();
    await page.getByLabel('Crossing time (s)').fill('4');
    await page.getByLabel('Turn rate (°/s)').fill('360');
    await button(page, 'Apply settings').click();
    await Promise.all([ready(page, 'a', 's'), ready(remote, 'j', 'k')]);
    await page.clock.install({ time: 1_000_000 });
    await page.clock.pauseAt(1_010_000);
    await button(page, 'Start match').click();
    const frame = await snapshot.promise;
    await expect(page.getByLabel('Game arena')).toBeVisible();
    await page.keyboard.down('s');
    const poses = frame.snakes.map(({ x, y, angle }) => ({ x, y, angle }));
    async function positions() {
      // WebGL can discard its buffer between simulated animation callbacks.
      const shot = await page.getByLabel('Game arena').screenshot();
      return page.evaluate(async ({ poses, image }) => {
        const png = Uint8Array.from(atob(image), ch => ch.charCodeAt(0));
        const arena = await createImageBitmap(new Blob([png], { type: 'image/png' }));
        const n = arena.width;
        const ctx = new OffscreenCanvas(n, n).getContext('2d')!;
        ctx.drawImage(arena, 0, 0);
        arena.close();
        const data = ctx.getImageData(0, 0, n, n).data;
        return poses.map(p => {
          let count = 0, x = 0, y = 0;
          for (let i = 0; i < data.length; i += 4) {
            if (data[i] < 250 || data[i + 1] < 250 || data[i + 2] < 250) continue;
            const dx = (i / 4 % n + .5) / n - p.x;
            const dy = (Math.floor(i / 4 / n) + .5) / n - p.y;
            const u = dx - Math.round(dx), v = dy - Math.round(dy);
            if (u * u + v * v > .05 ** 2) continue;
            x += u; y += v; count++;
          }
          if (!count) throw new Error(`Missing rendered head near ${p.x}, ${p.y}`);
          return {
            forward: (x * Math.cos(p.angle) + y * Math.sin(p.angle)) / count,
            right: (y * Math.cos(p.angle) - x * Math.sin(p.angle)) / count,
          };
        });
      }, { poses, image: shot.toString('base64') });
    }
    await page.clock.runFor(96);
    const [local, other] = await positions();
    expect(local.right).toBeGreaterThan(.004);
    expect(other.forward).toBeCloseTo(.25 * .05, 3);
    await page.clock.runFor(128);
    expect((await positions())[1].forward).toBeCloseTo(other.forward, 4);
    await page.keyboard.up('s');
  } finally { await remote.close(); }
});
test('a keyboard, remote player, viewer and WebGL-free phone share the result', async ({ origin, page, browser }) => {
  const invite = await createRoom(page, origin);
  const remote = await browser.newPage();
  const viewer = await browser.newPage({ viewport: { width: 844, height: 390 }, isMobile: true, hasTouch: true });
  const withoutGL = await chromium.launch({ args: ['--disable-webgl'] });
  const phone = await withoutGL.newPage({ viewport: { width: 844, height: 390 }, isMobile: true, hasTouch: true });
  try {
    await configure(page);
    await remote.goto(origin);
    await button(remote, 'Join room').click();
    await remote.getByLabel('Room code').fill(invite.slice(-6).toLowerCase());
    await button(remote, 'Join room').click();
    await expect(button(remote, 'Leave room')).toBeVisible();
    await joinRoom(viewer, invite, 'Watch');
    await phone.goto(await scanInvitation(page));
    await button(phone, 'Join room').click();
    await expect(phone.getByRole('alert')).toContainText('WebGL 2');
    await phone.getByText('Controller', { exact: true }).click();
    await button(phone, 'Join room').click();
    await addPlayer(page, 'Local', 'a', 's');
    await addPlayer(phone, 'Phone');
    await addPlayer(remote, 'Remote', 'j', 'k');
    await readyPhone(phone, await phone.context().newCDPSession(phone));
    await Promise.all([ready(page, 'a', 's'), ready(remote, 'j', 'k')]);
    await button(page, 'Start match').click();
    await expect(button(phone, 'Left')).toBeVisible();
    await button(phone, 'Left').tap();
    await expect(phone.locator('canvas')).toHaveCount(0);
    await button(viewer, 'Show scores').tap();
    await expect(viewer.getByLabel('Scoreboard')).toContainText('Remote');
    await button(viewer, 'Show arena').tap();
    await expect(viewer.getByLabel('Game arena')).toBeVisible();
    await expect(page.getByText('Final standings', { exact: true })).toBeVisible({ timeout: 15_000 });
    const standings = await page.getByRole('list').innerText();
    for (const device of [phone, remote, viewer]) {
      await expect(device.getByText('Final standings', { exact: true })).toBeVisible();
      expect(await device.getByRole('list').innerText()).toBe(standings);
    }
  } finally { await Promise.all([remote.close(), viewer.close(), withoutGL.close()]); }
});
test('a late player joins by match QR and enters next round with existing scores intact', async ({ page, browser, origin }) => {
  await createRoom(page, origin);
  await addPlayer(page, 'Ari', 'a', 's');
  await button(page, 'Add another player').click();
  await addPlayer(page, 'Bo', 'j', 'k');
  await ready(page, 'a', 's');
  await ready(page, 'j', 'k');
  await button(page, 'Start match').click();
  await button(page, 'Open menu').click();
  await button(page, 'Pause').click();
  await button(page, 'Open menu').click();
  await button(page, 'Invite to room').click();
  const late = await browser.newPage({ viewport: { width: 844, height: 390 }, isMobile: true, hasTouch: true });
  try {
    await joinRoom(late, await scanInvitation(page), 'Touch');
    await button(page, 'Back to menu').click();
    await button(page, 'Close menu').click();
    await late.getByRole('textbox', { name: 'Name' }).fill('Cam');
    await button(late, 'Add player').click();
    await expect(late.getByRole('heading', { name: 'Paused' })).toBeVisible();
    await expect(page.getByLabel('Scoreboard')).toContainText('Next round');
    await button(page, 'Resume').click();
    await expect(late.getByText(/Joining next round/)).toBeVisible({ timeout: 6500 });
    await expect(button(late, 'Left')).toHaveCount(0);
    await button(late, 'Show scores').tap();
    await expect(late.getByLabel('Scoreboard')).toContainText('Next round');
    await expect(button(late, 'Left')).toBeVisible({ timeout: 19_000 });
    await expect(late.getByLabel('Scoreboard')).toHaveCount(0);
    await expect(button(late, 'Show scores')).toHaveCount(0);
    const board = page.getByLabel('Scoreboard');
    await expect(board).toContainText('Round 2');
    await expect(board.getByRole('listitem').first()).toContainText('1');
    await expect(board.getByRole('listitem').filter({ hasText: 'Cam' })).toContainText('0');
  } finally { await late.close(); }
});
test('touch steering keeps receiving turns while a finger is down', async ({ page, browser, origin }) => {
  const invite = await createRoom(page, origin);
  const phone = await browser.newPage({ viewport: { width: 844, height: 390 }, isMobile: true, hasTouch: true });
  try {
    const cdp = await phone.context().newCDPSession(phone);
    const connected = phone.waitForEvent('websocket');
    await joinRoom(phone, invite, 'Touch');
    const socket = await connected;
    await addPlayer(phone, 'Phone');
    await addPlayer(page, 'Keyboard', 'a', 's');
    await readyPhone(phone, cdp);
    await ready(page, 'a', 's');
    await button(page, 'Start match').click();
    await expect(phone.getByLabel('Game arena')).toBeVisible();

    // Only the phone turns. Alternate sides to exclude the previous turn.
    const left = await center(button(phone, 'Left'), 1), right = await center(button(phone, 'Right'), 1);
    const delays: number[] = [];
    for (const pad of [left, right, left, right, left]) {
      const direction = pad === left ? -1 : 1;
      const sent = socket.waitForEvent('framesent', ({ payload }) => {
        if (typeof payload === 'string') return false;
        const cmd = fromBinary(CommandSchema, payload);
        return cmd.action === Action.STEER && (pad === left ? cmd.left : cmd.right);
      }).then(() => performance.now());
      const turned = socket.waitForEvent('framereceived', ({ payload }) => {
        if (typeof payload === 'string') return false;
        const frame = fromBinary(EventSchema, payload).frame;
        return frame?.snakes.some(s => Math.sign(s.turn) === direction) ?? false;
      }).then(() => performance.now());
      await touch(cdp, 'touchStart', pad);
      delays.push(await turned - await sent);
      await touch(cdp, 'touchEnd');
    }
    // A native gesture wait stalls every press. Ignore isolated CI delays.
    expect(delays.sort((a, b) => a - b)[2]).toBeLessThan(75);
  } finally { await phone.close(); }
});

for (const mode of ['Touch', 'Controller']) {
  test(`${mode} confirms with two fingers and sends held, sliding and released input`, async ({ page, browser, origin }) => {
    const invite = await createRoom(page, origin);
    const phone = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
    const cdp = await phone.context().newCDPSession(phone);
    const edges: string[] = [];
    let frames = 0;
    phone.on('websocket', socket => {
      socket.on('framesent', ({ payload }) => {
        if (typeof payload === 'string') return;
        const cmd = fromBinary(CommandSchema, payload);
        if (cmd.action === Action.STEER) edges.push(`${Number(cmd.left)}${Number(cmd.right)}`);
      });
      socket.on('framereceived', ({ payload }) => {
        if (typeof payload !== 'string' && fromBinary(EventSchema, payload).frame) frames++;
      });
    });
    try {
      await joinRoom(phone, invite, mode);
      await addPlayer(phone, 'Phone');
      await addPlayer(page, 'Keyboard', 'a', 's');
      await readyPhone(phone, cdp);
      await ready(page, 'a', 's');
      await button(page, 'Start match').click();
      await expect(phone.getByText('Rotate to landscape')).toBeVisible();
      await phone.setViewportSize({ width: 844, height: 390 });
      const left = button(phone, 'Left'), right = button(phone, 'Right');
      await expect(left).toBeVisible();
      const a = await center(left, 1), b = await center(right, 1);
      edges.length = 0;
      await touch(cdp, 'touchStart', a);
      await expect(left).toHaveAttribute('aria-pressed', 'true');
      await touch(cdp, 'touchMove', b);
      await expect(right).toHaveAttribute('aria-pressed', 'true');
      await touch(cdp, 'touchCancel');
      await expect(right).toHaveAttribute('aria-pressed', 'false');
      await touch(cdp, 'touchStart', a, { ...b, id: 2 });
      await expect(left).toHaveAttribute('aria-pressed', 'true');
      await expect(right).toHaveAttribute('aria-pressed', 'true');
      await touch(cdp, 'touchEnd');
      await expect.poll(() => edges.at(-1)).toBe('00');
      expect(edges).toEqual(expect.arrayContaining(['10', '01', '11']));
      if (mode === 'Controller') {
        expect(frames).toBe(0);
        await expect(phone.locator('canvas')).toHaveCount(0);
      } else {
        await expect.poll(() => frames).toBeGreaterThan(0);
        await expect(phone.getByLabel('Game arena')).toBeVisible();
      }
      await page.keyboard.press('Escape');
      await button(page, 'Pause').click();
      await expect(phone.getByText('Paused', { exact: true })).toBeVisible();
      await button(page, 'Resume').click();
      await expect(phone.getByText(/Resuming in/)).toBeVisible();
      await expect(phone.getByText('Paused', { exact: true })).not.toBeVisible();
    } finally { await phone.close(); }
  });
}
