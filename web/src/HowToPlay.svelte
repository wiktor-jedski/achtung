<script lang="ts">
  import { CircleHelp, X } from '@lucide/svelte';
  import { Effect, Target } from './wire/arena_pb';
  import { glyphs } from './arena/glyphs';
  import { targets } from './palette';

  let dialog: HTMLDialogElement;
  const legend = [
    { label: 'Self', color: targets[Target.PERSONAL] },
    { label: 'Others', color: targets[Target.OPPONENTS] },
    { label: 'All', color: targets[Target.GLOBAL] },
  ];
  const effects = [
    { effect: Effect.LARGER, label: 'Grow larger' },
    { effect: Effect.SMALLER, label: 'Grow smaller' },
    { effect: Effect.REVERSE, label: 'Reverse controls' },
    { effect: Effect.SHIELD, label: 'Become invulnerable' },
    { effect: Effect.OPEN, label: 'Open borders' },
    { effect: Effect.FASTER, label: 'Speed up' },
    { effect: Effect.SLOWER, label: 'Slow down' },
    { effect: Effect.GAPS, label: 'Leave more gaps' },
    { effect: Effect.CLEAR, label: 'Clear all trails' },
  ];
</script>

<button type="button" class="quiet help" aria-haspopup="dialog" onclick={() => dialog.showModal()}>
  <CircleHelp size={17} aria-hidden="true" />How to play
</button>
<dialog bind:this={dialog} aria-label="How to play">
  <header class="top">
    <h2>How to play</h2>
    <button class="quiet icon" aria-label="Close" onclick={() => dialog.close()}><X size={20} aria-hidden="true" /></button>
  </header>
  <ul class="legend" aria-label="Pickup targets">
    {#each legend as item (item.label)}
      <li><i style:background={item.color}></i>{item.label}</li>
    {/each}
  </ul>
  <ul class="effects" aria-label="Pickup effects">
    {#each effects as item (item.effect)}
      <li>
        <svg viewBox="-8 -8 16 16" aria-hidden="true">
          {#each glyphs[item.effect]! as path (path)}
            <polyline points={path.join(' ')} />
          {/each}
        </svg>
        <span>{item.label}</span>
      </li>
    {/each}
  </ul>
</dialog>

<style>
  .help { padding: 0; color: var(--muted); font-weight: 500; font-size: .9rem; gap: .4rem; white-space: nowrap; }
  .help:hover { background: transparent; color: var(--fg); }
  dialog { width: min(540px, calc(100vw - 1.5rem)); max-width: none; max-height: min(88svh, 620px); padding: clamp(.95rem, 2.5vw, 1.35rem); overflow: auto; box-shadow: 0 12px 48px #000a; }
  .top { display: flex; align-items: center; justify-content: space-between; gap: .75rem; margin-bottom: .75rem; }
  .top h2 { font-size: 1.25rem; font-weight: 780; line-height: 1.1; letter-spacing: -.035em; }
  ul { margin: 0; padding: 0; list-style: none; }
  .legend { display: flex; flex-wrap: wrap; gap: .4rem 1rem; padding-bottom: 1rem; border-bottom: 1px solid var(--line); font-size: .9rem; }
  .legend li { display: inline-flex; align-items: center; gap: .4rem; }
  .legend i { width: 1rem; height: 1rem; border-radius: 50%; border: 1px solid white; }
  .effects { display: grid; grid-template-columns: repeat(auto-fit, minmax(8.7rem, 1fr)); gap: 1rem .75rem; margin-top: 1rem; }
  .effects li { display: flex; align-items: center; gap: .55rem; font-size: .9rem; line-height: 1.25; }
  .effects svg { width: 2rem; height: 2rem; flex-shrink: 0; padding: .15rem; border-radius: 50%; border: 1px solid white; background: var(--raised); fill: none; stroke: white; stroke-width: 2.2; stroke-linecap: round; stroke-linejoin: round; }
</style>
