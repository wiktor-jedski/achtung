import { create, fromBinary, toBinary } from '@bufbuild/protobuf';
import { once } from 'node:events';
import { test, expect } from './fixtures';
import { Action, CommandSchema, EventSchema, Mode, type Event } from '../web/src/wire/arena_pb';
import type { Request } from '../web/src/client';

async function connect(origin: string) {
  const socket = new WebSocket(`${origin.replace('http:', 'ws:')}/ws`);
  socket.binaryType = 'arraybuffer';
  await once(socket, 'open');
  let seq = 0;
  return {
    async command(command: Request): Promise<Event> {
      const id = ++seq;
      const { promise, resolve } = Promise.withResolvers<Event>();
      function receive(message: MessageEvent<ArrayBuffer>) {
        const event = fromBinary(EventSchema, new Uint8Array(message.data));
        if (event.seq !== id) return;
        socket.removeEventListener('message', receive);
        resolve(event);
      }
      socket.addEventListener('message', receive);
      socket.send(toBinary(CommandSchema, create(CommandSchema, { ...command, seq: id })));
      return promise;
    },
    close() { socket.close(); },
  };
}

test('a TypeScript guest exchanges room settings and rejects conflicting identity across Go sockets', async ({ origin }) => {
  const host = await connect(origin);
  const guest = await connect(origin);
  try {
    const { room, welcome } = await host.command({ action: Action.CREATE, mode: Mode.KEYBOARD });
    expect(room?.code).toMatch(/^[a-hj-np-z2-9]{6}$/);
    expect(room?.players).toEqual([]);
    expect(welcome?.device).toBe(room?.host);
    expect(room?.settings?.values.turn).toBe(180);
    const name = 'Zoë';
    const player = { action: Action.ADD, name, color: 3 };
    expect((await host.command(player)).error).toBe('');
    const admission = await guest.command({ action: Action.JOIN, code: room!.code.toUpperCase(), mode: Mode.TOUCH });
    expect(admission.room?.code).toBe(room?.code);
    expect(admission.room?.players[0]).toMatchObject({ name, color: 3, device: room?.host });
    expect((await guest.command({ action: Action.ADD, name: 'ZOË', color: 1 })).error).not.toBe('');
    expect((await guest.command({ action: Action.ADD, name: 'Ben', color: 3 })).error).not.toBe('');
    expect((await guest.command({ action: Action.ADD, name: 'Ben', color: 1 })).error).toBe('');
    expect((await guest.command({ action: Action.STEER, player: admission.room!.players[0].id, left: true })).error).not.toBe('');
    const state = await host.command({ action: Action.SYNC });
    expect(state.room?.players.map(p => p.name)).toEqual([name, 'Ben']);
    const edit = { action: Action.EDIT, player: state.room!.players[0].id };
    expect((await host.command({ action: Action.START })).error).not.toBe('');
    expect((await host.command({ ...edit, leftKey: 'KeyA' })).error).toBe('');
    expect((await host.command({ action: Action.START })).error).not.toBe('');
    expect((await host.command({ ...edit, rightKey: 'KeyD' })).error).toBe('');
    expect((await host.command({ action: Action.START })).error).toBe('');
  } finally { guest.close(); host.close(); }
});

test('five full room slots still allow guests to join an existing room', async ({ origin }) => {
  const sockets = await Promise.all(Array.from({ length: 6 }, () => connect(origin)));
  try {
    const createRoom = { action: Action.CREATE, mode: Mode.KEYBOARD };
    expect((await sockets[0].command({ ...createRoom, code: 'ABCDEF' })).error).not.toBe('');
    expect((await sockets[1].command({ ...createRoom, token: 'wrong' })).error).not.toBe('');
    expect((await sockets[2].command({ action: Action.CREATE })).error).not.toBe('');
    const rooms = await Promise.all(sockets.slice(0, 5).map(s => s.command(createRoom)));
    expect(new Set(rooms.map(r => r.room?.code)).size).toBe(5);
    expect((await sockets[5].command(createRoom)).error).toMatch(/rooms/i);
    const join = { action: Action.JOIN, code: rooms[0].room!.code };
    expect((await sockets[5].command(join)).error).not.toBe('');
    const result = await sockets[5].command({ ...join, mode: Mode.TOUCH });
    expect(result.room?.devices).toHaveLength(2);
  } finally { sockets.forEach(s => s.close()); }
});
