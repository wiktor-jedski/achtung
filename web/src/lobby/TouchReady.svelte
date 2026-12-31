<script lang="ts">
  import { onDestroy } from 'svelte';
  import { ArrowLeft, ArrowRight } from '@lucide/svelte';
  import type { Player } from '../wire/arena_pb';
  import { colors } from '../palette';
  import type { Steer } from '../client';

  let { player, steer }: { player: Player; steer: Steer } = $props();
  const pointers = new Map<number, number>();
  let held = $state(0);
  let keys = 0;
  let pads: HTMLDivElement;

  function update() {
    let next = keys;
    for (const side of pointers.values()) next |= side;
    if (held === next) return;
    held = next;
    steer(player.id, !!(next & 1), !!(next & 2));
  }

  function move(event: PointerEvent) {
    if (!pointers.has(event.pointerId)) return;
    const rect = pads.getBoundingClientRect();
    pointers.set(event.pointerId, event.clientX < rect.left + rect.width / 2 ? 1 : 2);
    update();
  }

  function start(event: PointerEvent) {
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

<svelte:window onblur={clear} />

<p role="status">{player.ready ? `${player.name} is ready.` : 'Hold both sides or both arrow keys to get ready.'}</p>
<div bind:this={pads} style:--player={colors[player.color]} role="group" aria-label="Ready controls"
  onpointermove={move} onpointerup={stop} onpointercancel={stop} onlostpointercapture={stop}
  oncontextmenu={event => event.preventDefault()}>
  {#each [1, 2] as side (side)}
    <button aria-pressed={!!(held & side)} onpointerdown={start} onkeydown={keyboard} onkeyup={keyboard} onblur={clear}>
      {#if side === 1}<ArrowLeft size={30} /> Left{:else}<ArrowRight size={30} /> Right{/if}
    </button>
  {/each}
</div>

<style>
  p { color: var(--fg); margin: 0 0 .7rem; }
  div { display: grid; grid-template-columns: 1fr 1fr; gap: .55rem; touch-action: none; user-select: none; }
  button { display: flex; flex-direction: column; font-size: 1.1rem; height: clamp(88px, 18svh, 160px);
    touch-action: none; border: 2px solid var(--player); }
  div button[aria-pressed=true] { color: black; background: var(--player); border-color: var(--player); }
</style>
