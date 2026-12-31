import { create, fromBinary, toBinary } from '@bufbuild/protobuf';
import { Action, CommandSchema, EventSchema, type Command, type Event, type Mode } from './wire/arena_pb';

export type Request = Partial<Omit<Command, '$typeName' | '$unknown' | 'seq'>>;
export type Send = (command: Request) => Promise<void>;
export type Steer = (player: number, left: boolean, right: boolean) => void;

type Hooks = {
  event: (event: Event) => void;
  input: (player: number, left: boolean, right: boolean, seq: number) => void;
  error: (message: string) => void;
  status: (value: 'joining' | 'online' | 'recovering' | 'offline') => void;
  exit: (reason: string) => void;
};

type Reply = { resolve: () => void; reject: (error: Error) => void; action: Action };
const key = (code: string) => `achtung:${code}`;

export class Client {
  private hooks: Hooks;
  private ws?: WebSocket;
  private seq = 0;
  private pending = new Map<number, Reply>();
  private code = '';
  private retry?: number;
  private deadline = 0;
  private delay = 200;

  constructor(hooks: Hooks) { this.hooks = hooks; }

  join(code: string, mode: Mode) {
    this.hooks.status('joining');
    this.connect({ action: code ? Action.JOIN : Action.CREATE, code, mode });
  }

  recover(code: string): boolean {
    const token = sessionStorage.getItem(key(code));
    if (!token) return false;
    this.code = code;
    if (!this.deadline) this.deadline = Date.now() + 30_000;
    this.hooks.status('recovering');
    this.connect({ action: Action.RECOVER, code, token });
    return true;
  }

  private connect(hello: Request) {
    this.stop();
    this.seq = 0;
    const ws = new WebSocket(`${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}/ws`);
    this.ws = ws;
    ws.binaryType = 'arraybuffer';
    const timeout = window.setTimeout(() => ws.close(), 8_000);
    ws.onopen = () => {
      if (this.ws === ws) this.write(hello);
    };
    ws.onmessage = ({ data }) => {
      if (this.ws !== ws) return;
      let message: Event;
      try {
        message = fromBinary(EventSchema, new Uint8Array(data));
      } catch {
        this.exit('Invalid server response. Reload the page.');
        return;
      }
      if (message.closed) {
        const leaving = [...this.pending.values()].some(p => p.action === Action.LEAVE || p.action === Action.CLOSE);
        this.exit(leaving ? '' : message.closed);
        return;
      }
      if (message.error) {
        if (message.seq === 1) {
          this.exit(message.error);
          return;
        }
        const request = this.pending.get(message.seq);
        if (request?.action !== Action.EDIT) this.hooks.error(message.error);
        request?.reject(new Error(message.error));
      } else {
        if (message.welcome && message.room) {
          clearTimeout(timeout);
          this.code = message.room.code;
          sessionStorage.setItem(key(this.code), message.welcome.token);
          history.replaceState(null, '', `/r/${this.code}`);
          this.deadline = 0;
          this.delay = 200;
          this.hooks.status('online');
        }
        this.hooks.event(message);
        this.pending.get(message.seq)?.resolve();
      }
      this.pending.delete(message.seq);
    };
    ws.onclose = () => {
      clearTimeout(timeout);
      if (this.ws !== ws) return;
      this.ws = undefined;
      this.failPending();
      if (!this.code) {
        this.exit('Could not connect. Check the network and try again.');
        return;
      }
      if (!this.deadline) this.deadline = Date.now() + 30_000;
      if (Date.now() >= this.deadline) {
        this.exit('Connection lost. Reload to join a room.');
        return;
      }
      this.hooks.status('recovering');
      this.retry = window.setTimeout(() => this.recover(this.code), this.delay);
      this.delay = Math.min(2_000, this.delay * 2);
    };
  }

  private write(command: Request): number {
    const seq = ++this.seq;
    this.ws!.send(toBinary(CommandSchema, create(CommandSchema, { ...command, seq })));
    return seq;
  }

  send: Send = command => {
    if (this.ws?.readyState !== WebSocket.OPEN || this.deadline) {
      const error = 'Wait for the connection to return.';
      this.hooks.error(error);
      return Promise.reject(new Error(error));
    }
    const seq = this.write(command);
    const { promise, resolve, reject } = Promise.withResolvers<void>();
    this.pending.set(seq, { resolve, reject, action: command.action! });
    return promise;
  };

  steer: Steer = (player, left, right) => {
    if (this.ws?.readyState !== WebSocket.OPEN || this.deadline) return;
    const seq = this.write({ action: Action.STEER, player, left, right });
    this.hooks.input(player, left, right, seq);
  };

  private failPending() {
    for (const p of this.pending.values()) {
      if (p.action === Action.LEAVE || p.action === Action.CLOSE) p.resolve();
      else p.reject(new Error('Connection closed.'));
    }
    this.pending.clear();
  }

  stop() {
    clearTimeout(this.retry);
    this.ws?.close();
    this.ws = undefined;
    this.failPending();
  }

  private exit(reason: string) {
    this.stop();
    if (this.code) {
      sessionStorage.removeItem(key(this.code));
      history.replaceState(null, '', '/');
    }
    this.code = '';
    this.deadline = 0;
    this.hooks.status('offline');
    this.hooks.exit(reason);
  }
}
