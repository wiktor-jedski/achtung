import { chromium, devices, type Page, type Locator, type CDPSession } from '@playwright/test';
import jsQR from 'jsqr';
import { test, expect } from './fixtures';
import { fromBinary } from '@bufbuild/protobuf';
import { Action, CommandSchema, EventSchema, type Frame } from '../web/src/wire/arena_pb';

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });

async function createRoom(page: Page, origin: string) {
  await page.goto(origin);
  await button(page, 'Create room').click();
  await page.waitForURL(/\/r\/[a-hj-np-z2-9]{6}$/);
  await expect(page.getByLabel('Invite link')).toHaveValue(page.url());
  return page.url();
}

async function joinRoom(page: Page, invite: string) {
  await page.goto(invite);
  await expect(page.getByLabel('Room code')).toHaveValue(invite.slice(-6).toLowerCase());
  await expect(page.getByText(/^(Keyboard|Touch|Watch)$/)).toHaveCount(0);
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
  const names = page.getByRole('textbox', { name: 'Name', exact: true });
  const input = names.nth(await names.count());
  await button(page, 'Add player').click();
  await expect(input).toBeVisible();
  if (left && right) {
    await expect(page.getByRole('button', { name: /^Left key for/ }).last()).toBeFocused();
    await page.keyboard.press(left);
    await expect(page.getByRole('button', { name: /^Right key for/ }).last()).toBeFocused();
    await page.keyboard.press(right);
  }
  await input.fill(name);
  await input.press('Enter');
  await expect(button(page, `Remove ${name}`)).toBeVisible();
}

async function configure(host: Page) {
  await button(host, 'Match settings').click();
  await host.getByLabel('Target score').fill('1');
  await host.getByLabel('Warm-up (s)').fill('1');
  await host.getByLabel('Crossing time (s)').fill('4');
  await host.getByLabel('Enable pickups').uncheck();
  await button(host, 'Apply settings').click();
  await expect(button(host, 'Start match')).toBeVisible();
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

test('entry assigns controls by device, not window size, with no observer option', async ({ origin, page, browser }) => {
  const phone = await browser.newPage({ ...devices['Pixel 7'], viewport: { width: 960, height: 440 } });
  const noTouch = await browser.newPage({ ...devices['Pixel 7'], hasTouch: false });
  try {
    await page.setViewportSize({ width: 390, height: 844 });
    const invite = await createRoom(page, origin);
    await addPlayer(page, 'Desk', 'a', 's');
    await expect(button(page, 'Left key for Desk')).toHaveText('A');
    await joinRoom(phone, invite);
    await addPlayer(phone, 'Phone');
    await expect(button(phone, 'Left key for Phone')).toHaveCount(0);
    await expect(button(phone, 'Add player')).toHaveCount(0);
    await expect(button(page, 'Start match')).toBeEnabled();

    await noTouch.goto(invite);
    await expect(noTouch.locator('body')).toContainText('touch input');
    await expect(button(noTouch, 'Join room')).toHaveCount(0);
  } finally { await Promise.all([phone.close(), noTouch.close()]); }
});

test('keyboard slots exist before binding and only complete controls allow a start', async ({ origin, page }) => {
  await createRoom(page, origin);
  const start = button(page, 'Start match');
  const players = page.getByRole('region', { name: 'Players' });
  await expect(players.getByRole('listitem')).toHaveCount(0);
  await expect(start).toBeDisabled();
  await addPlayer(page, 'Ari', 'a', 's');
  await expect(start).toBeDisabled();
  await button(page, 'Add player').click();
  const left = button(page, 'Left key for Player 1');
  const right = button(page, 'Right key for Player 1');
  await expect(left).toBeFocused();
  await page.keyboard.press('a');
  await expect(players.getByRole('alert')).toContainText('in use');
  await page.keyboard.press('Escape');
  await expect(players.getByRole('listitem')).toHaveCount(2);
  await expect(start).toBeDisabled();
  await left.click();
  await page.keyboard.press('ArrowLeft');
  await expect(right).toBeFocused();
  await expect(start).toBeDisabled();
  await page.keyboard.press('ArrowLeft');
  await expect(players.getByRole('alert')).toContainText('in use');
  await page.keyboard.press('ArrowRight');
  await expect(start).toBeEnabled();

  await button(page, 'Left key for Ari').click();
  await page.keyboard.press('ControlLeft');
  await expect(button(page, 'Right key for Ari')).toHaveText('S');
  await button(page, 'Right key for Ari').click();
  await page.keyboard.press('Semicolon');
  await configure(page);
  await expect(start).toBeEnabled();
  await page.reload();
  await expect(button(page, 'Left key for Ari')).toHaveText('Left Ctrl');
  await expect(button(page, 'Right key for Ari')).toHaveText('Semicolon');
  await expect(left).toHaveText('Left arrow');
  await expect(right).toHaveText('Right arrow');
  await expect(start).toBeEnabled();
});

test('inline names and colors reach a guest who can take over and remove a player', async ({ origin, page, browser }) => {
  const invite = await createRoom(page, origin);
  const display = await browser.newPage();
  try {
    await joinRoom(display, invite.slice(0, -6) + invite.slice(-6).toUpperCase());
    await expect(display).toHaveURL(invite);
    await expect(button(display, 'Add player')).toBeVisible();
    await addPlayer(page, 'Ari', 'a', 's');
    await expect(display.getByText('Ari', { exact: true })).toBeVisible();
    const name = page.getByRole('textbox', { name: 'Name', exact: true });
    await name.fill('Cam');
    await name.blur();
    await expect(display.getByText('Cam', { exact: true })).toBeVisible();
    await button(page, 'Color for Cam').click();
    await button(page, 'Orange').click();
    await expect(display.getByTitle('Orange')).toBeVisible();
    await button(page, 'How to play').click();
    await expect(page.getByRole('dialog')).toContainText('Self');
    await page.keyboard.press('Escape');
    await button(page, 'Devices').click();
    await button(page, 'Make host').click();
    await expect(button(display, 'Start match')).toBeVisible();
    await page.reload();
    await expect(name).toHaveValue('Cam');
    await expect(button(page, 'Start match')).not.toBeVisible();
    await button(display, 'Remove Cam').click();
    await expect(name).toHaveCount(0);
    await button(display, 'Close room').click();
    await button(display, 'Confirm close').click();
    await expect(page).toHaveURL(origin + '/');
    await expect(page.getByRole('alert')).toContainText(/closed/i);
  } finally { await display.close(); }
});

test('a solo player can finish a match and remove the computer on rematch', async ({ page, origin }) => {
  await createRoom(page, origin);
  await configure(page);
  await button(page, 'Add computer').click();
  await expect(button(page, 'Remove Computer 1')).toBeVisible();
  await expect(page.getByRole('button', { name: /key for Computer/ })).toHaveCount(0);
  const start = button(page, 'Start match');
  await expect(start).toBeDisabled();
  await addPlayer(page, 'Ari', 'a', 's');
  await start.click();
  const board = page.getByLabel('Scoreboard');
  await expect(board).toContainText('Computer 1');
  await expect(board.getByRole('img', { name: 'Computer', exact: true })).toBeVisible();
  await expect(board.getByLabel('Disconnected')).toHaveCount(0);
  await button(page, 'Open menu').click();
  await expect(button(page, 'Restart round')).toBeEnabled();
  await button(page, 'Close menu').click();
  const final = page.getByRole('region', { name: 'Final standings' });
  await expect(final).toBeVisible({ timeout: 15_000 });
  await expect(final.getByRole('listitem').first().getByText('1', { exact: true })).toBeVisible();
  await button(page, 'Rematch').click();
  await expect(start).toBeEnabled();
  await button(page, 'Remove Computer 1').click();
  await expect(start).toBeDisabled();
  await expect(button(page, 'Left key for Ari')).toHaveText('A');
});

test('a phone host can add a computer and transfer it to a keyboard host', async ({ origin, browser, page }) => {
  const phone = await browser.newPage({ ...devices['Pixel 7'], viewport: { width: 844, height: 390 } });
  try {
    const invite = await createRoom(phone, origin);
    await addPlayer(phone, 'Jo');
    await expect(button(phone, 'Add player')).toHaveCount(0);
    await button(phone, 'Add computer').tap();
    await expect(button(phone, 'Start match')).toBeEnabled();
    await joinRoom(page, invite);
    await expect(button(page, 'Add computer')).toHaveCount(0);
    await expect(button(page, 'Remove Computer 1')).toHaveCount(0);
    await expect(page.getByText('Computer 1', { exact: true })).toBeVisible();
    await addPlayer(page, 'Bo', 'j', 'k');
    await button(phone, 'Devices').tap();
    await button(phone, 'Make host').tap();
    const row = page.getByRole('listitem', { name: 'Computer 1' });
    await row.getByRole('textbox').fill('Rivet');
    await row.getByRole('textbox').press('Enter');
    await button(page, 'Color for Rivet').click();
    await button(page, 'Lavender').click();
    await button(phone, 'Back to room').tap();
    const renamed = phone.getByRole('listitem', { name: 'Rivet' });
    await expect(renamed.getByTitle('Lavender')).toBeVisible();
    await expect(renamed.getByRole('img', { name: 'Computer', exact: true })).toBeVisible();
    await expect(button(phone, 'Add computer')).toHaveCount(0);
    await button(page, 'Start match').click();
    await expect(page.getByLabel('Scoreboard').getByRole('listitem')).toHaveCount(3);
    await expect(page.getByLabel('Scoreboard')).toContainText('Rivet');
    await expect(button(phone, 'Left')).toBeVisible();
  } finally { await phone.close(); }
});

test('two browsers finish the same match, carry controls to a rematch and start again', async ({ page, browser, origin }) => {
  const invite = await createRoom(page, origin);
  const remote = await browser.newPage();
  try {
    await joinRoom(remote, invite);
    await Promise.all([addPlayer(page, 'Ari', 'a', 's'), addPlayer(remote, 'Bo', 'j', 'k')]);
    await configure(page);
    await button(page, 'Start match').click();
    await expect(remote.getByLabel('Game arena')).toBeVisible();
    const board = page.getByLabel('Scoreboard');
    await expect(board).toContainText('Round 1');
    await expect(page.getByText('Final standings', { exact: true })).toBeVisible({ timeout: 15_000 });
    await expect(remote.getByRole('heading', { level: 1 })).toHaveText(await page.getByRole('heading', { level: 1 }).innerText());
    await expect.poll(() => remote.getByRole('list').innerText()).toBe(await page.getByRole('list').innerText());
    await expect(page.getByRole('listitem').first()).toContainText('1');
    await button(page, 'Rematch').click();
    await expect(button(page, 'Start match')).toBeEnabled();
    await expect(button(remote, 'Left key for Bo')).toHaveText('J');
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
    await joinRoom(remote, invite);
    await addPlayer(page, 'Local', 'a', 's');
    await addPlayer(remote, 'Remote', 'j', 'k');
    await button(page, 'Match settings').click();
    await page.getByLabel('Crossing time (s)').fill('4');
    await page.getByLabel('Turn rate (°/s)').fill('360');
    await button(page, 'Apply settings').click();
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

test('a browser without WebGL 2 sees the missing capability before joining', async ({ origin }) => {
  const withoutGL = await chromium.launch({ args: ['--disable-webgl'] });
  try {
    const phone = await withoutGL.newPage({ viewport: { width: 844, height: 390 }, isMobile: true, hasTouch: true });
    await phone.goto(origin);
    await expect(phone.locator('body')).toContainText('WebGL 2');
    await expect(button(phone, 'Create room')).toHaveCount(0);
  } finally { await withoutGL.close(); }
});

test('keyboard and touch players share results and eliminated phones can check scores', async ({ origin, page, browser }) => {
  const invite = await createRoom(page, origin);
  const remote = await browser.newPage();
  const secondPhone = await browser.newPage({ viewport: { width: 844, height: 390 }, isMobile: true, hasTouch: true });
  const phone = await browser.newPage({ viewport: { width: 844, height: 390 }, isMobile: true, hasTouch: true });
  try {
    await configure(page);
    await remote.goto(origin);
    await button(remote, 'Join room').click();
    await remote.getByLabel('Room code').fill(invite.slice(-6).toUpperCase());
    await expect(remote.getByLabel('Room code')).toHaveValue(invite.slice(-6));
    await button(remote, 'Join room').click();
    await expect(button(remote, 'Leave room')).toBeVisible();
    await joinRoom(secondPhone, invite);
    await joinRoom(phone, await scanInvitation(page));
    await addPlayer(page, 'Local', 'a', 's');
    await addPlayer(phone, 'Phone');
    await expect(button(phone, 'Add player')).toHaveCount(0);
    await addPlayer(remote, 'Remote', 'j', 'k');
    await addPlayer(secondPhone, 'Tablet');
    await button(page, 'Start match').click();
    await expect(phone.getByLabel('Game arena')).toBeVisible();
    await expect(button(phone, 'Show scores')).toHaveCount(0);
    await button(phone, 'Left').tap();
    const out = await Promise.any([phone, secondPhone].map(async device => {
      await button(device, 'Show scores').waitFor({ timeout: 12_000 });
      return device;
    }));
    await button(out, 'Show scores').tap();
    await expect(out.getByLabel('Scoreboard')).toContainText('Remote');
    await button(out, 'Show arena').tap();
    await expect(out.getByLabel('Game arena')).toBeVisible();
    await expect(page.getByText('Final standings', { exact: true })).toBeVisible({ timeout: 15_000 });
    const standings = await page.getByRole('list').innerText();
    for (const device of [phone, remote, secondPhone]) {
      await expect(device.getByText('Final standings', { exact: true })).toBeVisible();
      expect(await device.getByRole('list').innerText()).toBe(standings);
    }
  } finally { await Promise.all([remote.close(), secondPhone.close(), phone.close()]); }
});

test('a late player joins by match QR and enters next round with existing scores intact', async ({ page, browser, origin }) => {
  await createRoom(page, origin);
  await addPlayer(page, 'Ari', 'a', 's');
  await addPlayer(page, 'Bo', 'j', 'k');
  await button(page, 'Start match').click();
  await button(page, 'Open menu').click();
  await button(page, 'Pause').click();
  await button(page, 'Open menu').click();
  await button(page, 'Invite to room').click();
  const late = await browser.newPage({ viewport: { width: 844, height: 390 }, isMobile: true, hasTouch: true });
  try {
    await joinRoom(late, await scanInvitation(page));
    await expect(late.getByLabel('Game arena')).toHaveCount(0);
    await button(page, 'Back to menu').click();
    await button(page, 'Close menu').click();
    await addPlayer(late, 'Cam');
    await expect(late.getByText('Paused', { exact: true })).toBeVisible();
    await expect(page.getByLabel('Scoreboard')).toContainText('Next round');
    await button(page, 'Resume').click();
    await expect(late.getByText('Paused', { exact: true })).toHaveCount(0);
    await expect(late.getByText('Joining next round')).toBeVisible();
    await expect(button(late, 'Show arena')).toHaveCount(0);
    await expect(late.getByLabel('Game arena')).toHaveCount(0);
    await expect(button(late, 'Left')).toHaveCount(0);
    await expect(button(late, 'Left')).toBeVisible({ timeout: 19_000 });
    await expect(late.getByLabel('Game arena')).toBeVisible();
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
    await joinRoom(phone, invite);
    const socket = await connected;
    await addPlayer(phone, 'Phone');
    await addPlayer(page, 'Keyboard', 'a', 's');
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

test('touch sends held, sliding, dual and released input across rotation and pause', async ({ page, browser, origin }) => {
  const invite = await createRoom(page, origin);
  const phone = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
  const cdp = await phone.context().newCDPSession(phone);
  const edges: string[] = [];
  phone.on('websocket', socket => {
    socket.on('framesent', ({ payload }) => {
      if (typeof payload === 'string') return;
      const cmd = fromBinary(CommandSchema, payload);
      if (cmd.action === Action.STEER) edges.push(`${Number(cmd.left)}${Number(cmd.right)}`);
    });
  });
  try {
    await joinRoom(phone, invite);
    await addPlayer(phone, 'Phone');
    await addPlayer(page, 'Keyboard', 'a', 's');
    await button(page, 'Start match').click();
    await expect(phone.getByText('Rotate to landscape')).toBeVisible();
    await phone.setViewportSize({ width: 844, height: 390 });
    const left = button(phone, 'Left'), right = button(phone, 'Right');
    await expect(left).toBeVisible();
    const a = await center(left, 1), b = await center(right, 1);
    await touch(cdp, 'touchStart', a);
    await expect(left).toHaveAttribute('aria-pressed', 'true');
    await expect(left).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)');
    await touch(cdp, 'touchMove', b);
    await expect(left).toHaveAttribute('aria-pressed', 'false');
    await expect(right).toHaveAttribute('aria-pressed', 'true');
    await expect(right).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)');
    await touch(cdp, 'touchCancel');
    await expect(right).toHaveAttribute('aria-pressed', 'false');
    await touch(cdp, 'touchStart', a, { ...b, id: 2 });
    await expect(left).toHaveAttribute('aria-pressed', 'true');
    await expect(right).toHaveAttribute('aria-pressed', 'true');
    await touch(cdp, 'touchEnd');
    await expect.poll(() => edges.at(-1)).toBe('00');
    expect(edges).toEqual(expect.arrayContaining(['10', '01', '11']));
    await expect(phone.getByLabel('Game arena')).toBeVisible();
    await page.keyboard.press('Escape');
    await button(page, 'Pause').click();
    await expect(phone.getByText('Paused', { exact: true })).toBeVisible();
    await button(page, 'Resume').click();
    await expect(phone.getByText(/Resuming in/)).toBeVisible();
    await expect(phone.getByText('Paused', { exact: true })).not.toBeVisible();
  } finally { await phone.close(); }
});
