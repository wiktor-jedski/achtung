<script lang="ts">
  import { onDestroy } from 'svelte';
  import { on } from 'svelte/events';
  import { ArrowLeft, ArrowRight } from '@lucide/svelte';
  import type { Player } from '../wire/arena_pb';
  import type { Steer } from '../client';
  import { colors } from '../palette';

  let { player, steer }: { player: Player; steer: Steer } = $props();
  const pointers = new Map<number, number>();
  let pads: HTMLDivElement;
  let held = $state(0);
  let keys = 0;

  function update() {
    let next = keys;
    for (const side of pointers.values()) next |= side;
    if (next === held) return;
    held = next;
    steer(player.id, !!(next & 1), !!(next & 2));
  }

  function move(event: PointerEvent) {
    if (!pointers.has(event.pointerId)) return;
    // Crossing the arena releases both zones until the pointer reaches the other side.
    const left = pads.firstElementChild!.getBoundingClientRect();
    const right = pads.lastElementChild!.getBoundingClientRect();
    const x = event.clientX;
    const inside = event.clientY >= left.top && event.clientY < left.bottom;
    const side = x >= left.left && x < left.right ? 1 : x >= right.left && x < right.right ? 2 : 0;
    pointers.set(event.pointerId, inside ? side : 0);
    update();
  }

  // Chromium can defer socket updates while it waits for a native gesture.
  function consumeTouches(node: HTMLDivElement) {
    return on(node, 'touchstart', event => event.preventDefault(), { passive: false });
  }

  function start(event: PointerEvent) {
    if (event.button !== 0) return;
    event.preventDefault();
    pads.setPointerCapture(event.pointerId);
    pointers.set(event.pointerId, 0);
    move(event);
  }

  function stop(event: PointerEvent) {
    if (pointers.delete(event.pointerId)) update();
  }

  function keyboard(event: KeyboardEvent) {
    const side = event.code === 'ArrowLeft' ? 1 : event.code === 'ArrowRight' ? 2 : 0;
    if (!side) return;
    event.preventDefault();
    keys = event.type === 'keydown' ? keys | side : keys & ~side;
    update();
  }

  function clear() {
    pointers.clear();
    keys = 0;
    update();
  }
  onDestroy(clear);
</script>

<svelte:window onblur={clear} onresize={clear} />
<svelte:document onvisibilitychange={() => { if (document.hidden) clear(); }} />

<div bind:this={pads} {@attach consumeTouches} role="group" aria-label="Steering" style:--player={colors[player.color]}
  onpointermove={move} onpointerup={stop} onpointercancel={stop} onlostpointercapture={stop}
  oncontextmenu={event => event.preventDefault()}>
  {#each [1, 2] as side (side)}
    <button aria-label={side === 1 ? 'Left' : 'Right'} aria-pressed={!!(held & side)}
      onpointerdown={start} onkeydown={keyboard} onkeyup={keyboard} onblur={clear}>
      <span>{#if side === 1}<ArrowLeft size={32}/>{:else}<ArrowRight size={32}/>{/if}</span>
    </button>
  {/each}
</div>

<style>
  div { position: absolute; inset: 0; display: grid; grid-template-columns: 1fr 1fr;
    gap: var(--size); touch-action: none; }
  button, button:not(:disabled):hover { border: 0; padding: 0; background: transparent;
    touch-action: none; outline-offset: -4px; transition: none; }
  span { display: grid; place-items: center; width: min(60px, 100%); aspect-ratio: 1;
    border-radius: 50%; border: 3px solid transparent; }
  button[aria-pressed=true] span { border-color: var(--player); }
</style>
