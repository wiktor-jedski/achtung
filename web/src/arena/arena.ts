import type { Frame, RoomState } from '../wire/arena_pb';
import { ArenaModel } from './model';
import { Renderer } from './renderer';

export class Arena {
  private model = new ArenaModel();
  private renderer?: Renderer;
  private animation = 0;

  mount(canvas: HTMLCanvasElement): void {
    this.unmount();
    if (this.model.controller) return;
    this.renderer = new Renderer(canvas);
    this.draw();
  }

  private draw = () => {
    this.renderer!.draw(this.model, performance.now());
    this.animation = requestAnimationFrame(this.draw);
  };

  unmount(): void {
    cancelAnimationFrame(this.animation);
    this.renderer?.dispose();
    this.renderer = undefined;
  }

  clear(): void {
    const epoch = this.model.trailEpoch;
    this.model = new ArenaModel();
    this.model.trailEpoch = epoch + 1;
  }

  update(room: RoomState, device: number): void {
    this.model.updateRoom(room, device);
    if (this.model.controller && this.renderer) this.unmount();
  }

  frame(frame: Frame): void {
    this.model.applyFrame(frame);
  }

  input(player: number, left: boolean, right: boolean, seq: number): void {
    this.model.input(player, left, right, seq);
  }
}
