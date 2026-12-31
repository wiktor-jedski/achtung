import { Shapes, stride, swatches } from './geometry';
import type { ArenaModel } from './model';

const vertex = `#version 300 es
layout(location=0) in vec2 corner;
layout(location=1) in vec4 ends;
layout(location=2) in vec3 style;
uniform float side;
uniform vec3 palette[${swatches.length}];
out vec2 position;
flat out vec2 path;
flat out float radius;
flat out vec3 ink;
flat out float sweep;
void main() {
  vec2 start = ends.xy * side;
  path = (ends.zw - ends.xy) * side;
  radius = style.x * side;
  ink = palette[int(style.y)];
  sweep = style.z;
  float pad = radius + 1.0;
  if (sweep > 0.0) {
    path.x = ends.z * side;
    position = corner * (path.x + pad);
  } else {
    position = path * .5 + corner * (abs(path) * .5 + pad);
  }
  vec2 point = (start + position) / side;
  gl_Position = vec4(point * vec2(2, -2) + vec2(-1, 1), 0, 1);
}`;

const fragment = `#version 300 es
precision highp float;
in vec2 position;
flat in vec2 path;
flat in float radius;
flat in vec3 ink;
flat in float sweep;
out vec4 pixel;
void main() {
  float distanceToPath;
  if (sweep > 0.0) {
    // Measure clockwise from twelve o'clock.
    float angle = atan(position.x, -position.y);
    if (angle < 0.0) angle += 6.2831853;
    if (angle > sweep * 6.2831853) discard;
    distanceToPath = abs(length(position) - path.x);
  } else {
    float t = clamp(dot(position, path) / max(dot(path, path), 1e-10), 0., 1.);
    distanceToPath = length(position - t * path);
  }
  float coverage = clamp(radius + .5 - distanceToPath, 0., 1.);
  pixel = vec4(ink, coverage);
}`;

function program(gl: WebGL2RenderingContext) {
  const result = gl.createProgram()!;
  function attach(type: number, source: string) {
    const shader = gl.createShader(type)!;
    gl.shaderSource(shader, source);
    gl.compileShader(shader);
    gl.attachShader(result, shader);
    gl.deleteShader(shader);
  }
  attach(gl.VERTEX_SHADER, vertex);
  attach(gl.FRAGMENT_SHADER, fragment);
  gl.linkProgram(result);
  if (!gl.getProgramParameter(result, gl.LINK_STATUS)) {
    const message = gl.getProgramInfoLog(result);
    gl.deleteProgram(result);
    throw new Error(`WebGL 2 shader error: ${message}`);
  }
  return result;
}

// Rasterize each confirmed trail once. Only a snapshot, resize or restored
// context needs the full list of world-space segments again.
class Surface {
  private readonly gl: WebGL2RenderingContext;
  private readonly shader: WebGLProgram;
  private readonly quad: WebGLBuffer;
  private readonly instances: WebGLBuffer;
  private readonly texture: WebGLRenderbuffer;
  private readonly field: WebGLFramebuffer;
  private readonly vao: WebGLVertexArrayObject;
  private readonly side: WebGLUniformLocation;
  private size = 0;
  private capacity = 0;
  private drawn = 0;
  private revision = -1;

  constructor(gl: WebGL2RenderingContext) {
    this.gl = gl;
    this.shader = program(gl);
    gl.useProgram(this.shader);
    this.side = gl.getUniformLocation(this.shader, 'side')!;
    const rgb = new Float32Array(swatches.length * 3);
    for (let i = 0; i < swatches.length; i++) {
      const color = parseInt(swatches[i].slice(1), 16);
      rgb[i * 3] = (color >> 16) / 255;
      rgb[i * 3 + 1] = ((color >> 8) & 255) / 255;
      rgb[i * 3 + 2] = (color & 255) / 255;
    }
    gl.uniform3fv(gl.getUniformLocation(this.shader, 'palette[0]'), rgb);
    this.vao = gl.createVertexArray()!;
    gl.bindVertexArray(this.vao);
    this.quad = gl.createBuffer()!;
    gl.bindBuffer(gl.ARRAY_BUFFER, this.quad);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
    gl.enableVertexAttribArray(0);
    gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
    this.instances = gl.createBuffer()!;
    gl.bindBuffer(gl.ARRAY_BUFFER, this.instances);
    gl.vertexAttribPointer(1, 4, gl.FLOAT, false, stride * 4, 0);
    gl.vertexAttribPointer(2, 3, gl.FLOAT, false, stride * 4, 16);
    for (let i = 1; i <= 2; i++) {
      gl.enableVertexAttribArray(i);
      gl.vertexAttribDivisor(i, 1);
    }
    this.texture = gl.createRenderbuffer()!;
    gl.bindRenderbuffer(gl.RENDERBUFFER, this.texture);
    this.field = gl.createFramebuffer()!;
    gl.bindFramebuffer(gl.FRAMEBUFFER, this.field);
    gl.framebufferRenderbuffer(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.RENDERBUFFER, this.texture);
    gl.enable(gl.BLEND);
    gl.blendFuncSeparate(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA, gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
    gl.clearColor(0, 0, 0, 1);
  }

  private draw(batch: Shapes, start = 0) {
    const count = batch.length - start;
    if (!count) return;
    const gl = this.gl;
    if (this.capacity < count) {
      this.capacity = Math.max(count, this.capacity * 2, 4096);
      gl.bufferData(gl.ARRAY_BUFFER, this.capacity * 4, gl.STREAM_DRAW);
    }
    gl.bufferSubData(gl.ARRAY_BUFFER, 0, batch.data, start, count);
    gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, count / stride);
  }

  paint(model: ArenaModel, overlay: Shapes) {
    const gl = this.gl;
    const w = gl.drawingBufferWidth;
    const h = gl.drawingBufferHeight;
    const size = Math.min(w, h);
    if (!size) return;
    if (size !== this.size) {
      this.size = size;
      gl.uniform1f(this.side, size);
      gl.bindRenderbuffer(gl.RENDERBUFFER, this.texture);
      gl.renderbufferStorage(gl.RENDERBUFFER, gl.RGBA8, size, size);
      this.revision = -1;
    }
    if (this.revision !== model.trailEpoch || this.drawn !== model.trails.length) {
      gl.bindFramebuffer(gl.DRAW_FRAMEBUFFER, this.field);
      gl.viewport(0, 0, size, size);
      if (this.revision !== model.trailEpoch) {
        gl.clear(gl.COLOR_BUFFER_BIT);
        this.revision = model.trailEpoch;
        this.drawn = 0;
      }
      this.draw(model.trails, this.drawn);
      this.drawn = model.trails.length;
      gl.bindFramebuffer(gl.DRAW_FRAMEBUFFER, null);
    }
    const x = (w - size) >> 1;
    const y = (h - size) >> 1;
    // Initialize the discarded drawing buffer before copying the retained field.
    gl.clear(gl.COLOR_BUFFER_BIT);
    gl.bindFramebuffer(gl.READ_FRAMEBUFFER, this.field);
    gl.blitFramebuffer(0, 0, size, size, x, y, x + size, y + size, gl.COLOR_BUFFER_BIT, gl.NEAREST);
    gl.bindFramebuffer(gl.READ_FRAMEBUFFER, null);
    gl.viewport(x, y, size, size);
    this.draw(overlay);
  }

  dispose() {
    const gl = this.gl;
    gl.useProgram(null);
    gl.bindVertexArray(null);
    gl.deleteVertexArray(this.vao);
    gl.deleteBuffer(this.quad);
    gl.deleteBuffer(this.instances);
    gl.deleteFramebuffer(this.field);
    gl.deleteRenderbuffer(this.texture);
    gl.deleteProgram(this.shader);
  }
}

export class Renderer {
  private readonly canvas: HTMLCanvasElement;
  private readonly gl: WebGL2RenderingContext;
  private readonly observer = new ResizeObserver(() => this.resize());
  private readonly overlay = new Shapes();
  private surface?: Surface;
  private ratio = 0;
  private side = 0;

  constructor(canvas: HTMLCanvasElement) {
    this.canvas = canvas;
    const gl = canvas.getContext('webgl2', { alpha: false, antialias: false, depth: false });
    if (!gl) throw new Error('The arena requires WebGL 2.');
    this.gl = gl;
    this.surface = new Surface(gl);
    this.resize();
    this.observer.observe(canvas);
    canvas.addEventListener('webglcontextlost', this.lost);
    canvas.addEventListener('webglcontextrestored', this.restored);
  }

  private lost = (event: Event) => {
    event.preventDefault();
    this.surface = undefined;
  };

  private restored = () => {
    this.surface = new Surface(this.gl);
    this.resize();
  };

  private resize() {
    const box = this.canvas.getBoundingClientRect();
    this.ratio = window.devicePixelRatio;
    const w = Math.round(box.width * this.ratio);
    const h = Math.round(box.height * this.ratio);
    this.side = Math.min(w, h);
    if (!this.side) return;
    if (this.canvas.width !== w) this.canvas.width = w;
    if (this.canvas.height !== h) this.canvas.height = h;
  }

  draw(model: ArenaModel, now: number) {
    if (window.devicePixelRatio !== this.ratio) this.resize();
    if (!this.surface || !this.side) return;
    this.overlay.length = 0;
    model.compose(this.overlay, now, this.ratio / this.side, 1 / this.side);
    this.surface.paint(model, this.overlay);
  }

  dispose() {
    this.observer.disconnect();
    this.canvas.removeEventListener('webglcontextlost', this.lost);
    this.canvas.removeEventListener('webglcontextrestored', this.restored);
    this.surface?.dispose();
  }
}
