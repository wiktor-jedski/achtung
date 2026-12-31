<script lang="ts">
  import { onDestroy } from 'svelte';
  import { Menu, RotateCw, Trophy, WifiOff } from '@lucide/svelte';
  import type { Arena } from '../arena/arena';
  import type { Send, Steer } from '../client';
  import { colors, colorNames } from '../palette';
  import { Action, Mode, Phase, type Player, type RoomState } from '../wire/arena_pb';
  import MatchMenu from './MatchMenu.svelte';
  import Steering from './Steering.svelte';

  let { room, device, arena, send, steer, mobile, menu = $bindable(false) }: {
    room: RoomState;
    device: number;
    arena: Arena;
    send: Send;
    steer: Steer;
    mobile: boolean;
    menu: boolean;
  } = $props();

  const mode = $derived(room.devices.find(d => d.id === device)?.mode);
  const controller = $derived(mode === Mode.CONTROLLER);
  const touch = $derived(controller || mode === Mode.TOUCH);
  const compact = $derived(mobile || touch);
  const host = $derived(room.host === device);
  const own = $derived(room.players.filter(p => p.device === device));
  const playing = $derived(own.some(p => p.alive));
  const warmup = $derived(room.phase === Phase.WARMUP);
  const waiting = $derived(room.phase === Phase.WAITING);
  const final = $derived(room.phase === Phase.FINAL);
  const winner = $derived(room.players.find(p => p.id === room.winner));
  const result = $derived(winner ? `${winner.name} wins the round` : room.winner ? 'Round complete' : 'Draw');
  const eligible = $derived(compact && !playing && !waiting && !final);
  let scores = $state(false);

  // Show awarded points immediately, but keep the starting order through result play.
  function startingScore(player: Player) {
    const awarded = room.phase === Phase.RESULT && player.id === room.winner;
    return player.score - Number(awarded);
  }
  const standings = $derived(room.players.toSorted((a, b) => startingScore(b) - startingScore(a)));

  function mount(canvas: HTMLCanvasElement) {
    arena.mount(canvas);
    return () => arena.unmount();
  }

  function escape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || event.repeat || menu) return;
    event.preventDefault();
    menu = true;
  }

  $effect(() => {
    if (!eligible || warmup) scores = false;
  });
  $effect(() => { if (final) menu = false; });
  onDestroy(() => { menu = false; });
</script>

<svelte:window onkeydown={escape} />

{#snippet scoreboard()}
  <div class="board">
    {#if scores && room.phase === Phase.RESULT}
      <strong role="status" style:color={winner && colors[winner.color]}>{result} ({room.seconds})</strong>
    {:else}
      <strong>Round {room.round}</strong>
    {/if}
    {#if room.settings}
      <small>First to {room.settings.values.target}, lead by {room.settings.values.lead}</small>
    {/if}
    <ol>
      {#each standings as player (player.id)}
        {const offline = $derived(!room.devices.some(d => d.id === player.device && d.connected))}
        {const out = $derived(!final && !waiting && !player.alive && !player.pending)}
        <li class={{out}}>
          <span class="swatch" role="img" aria-label={colorNames[player.color]} style:background={colors[player.color]}></span>
          <span class="name">{player.name}</span>
          {#if offline}<span role="img" aria-label="Disconnected" title="Disconnected"><WifiOff size={16}/></span>{/if}
          {#if player.pending}<small>Next round</small>{:else if out}<small>Out</small>{/if}
          <b>{player.score}</b>
        </li>
      {/each}
    </ol>
  </div>
{/snippet}

<main class={{compact, touch, controller, field: !waiting && !final}}>
  {#if final || waiting}
    <section class="summary" aria-label={final ? 'Final standings' : 'Waiting for players'}>
      {#if final}
        <Trophy size={34} color="var(--accent)" />
        <h1>{winner ? `${winner.name} wins the match` : 'Match complete'}</h1>
        <h2>Final standings</h2>
      {:else}
        <h1>Waiting for players</h1>
        <p>Play continues when two players are connected.</p>
      {/if}
      {@render scoreboard()}
      {#if final}
        {#if host}
          <button class="primary" onclick={() => send({action: Action.RESET}).catch(() => {})}>Rematch</button>
          <small>Return to the lobby to confirm players.</small>
        {:else}
          <p>Waiting for the host to start a rematch.</p>
        {/if}
      {/if}
    </section>
  {:else}
    {#if !controller}
      <canvas {@attach mount} class={{concealed: scores}} aria-label="Game arena"></canvas>
    {/if}
    {#if touch && own[0]?.alive && !menu && (!room.paused || room.resumeSeconds)}
      {#key room.round}<Steering player={own[0]} {steer} />{/key}
    {/if}
    {#if !compact}
      <aside aria-label="Scoreboard">{@render scoreboard()}</aside>
    {:else if eligible}
      {#if scores}
        <section class="replacement" aria-label="Scoreboard">{@render scoreboard()}</section>
      {/if}
      <button class="toggle" aria-label={scores ? (controller ? 'Show controls' : 'Show arena') : 'Show scores'}
        onclick={() => scores = !scores}></button>
    {/if}

    {#if !scores && !room.paused}
      {#if warmup}
        <div class="warmup" role="status">Warm-up <b>{room.seconds}</b></div>
      {:else if room.phase === Phase.RESULT}
        <div class="result" role="status" style:color={winner && colors[winner.color]}>
          {result}<b>{room.seconds}</b>
        </div>
      {/if}
      {#if !playing}
        <div class="watching">
          {own.some(p => p.pending) ? 'Joining next round' : own.length ? 'Eliminated' : 'Spectating'}
          {#if compact}<small>Tap for scores</small>{/if}
        </div>
      {/if}
    {/if}
    {#if touch}
      <div class="rotation"><RotateCw size={18} />Rotate to landscape</div>
    {/if}
  {/if}

  {#if room.paused}
    <div class="pause" role="status">
      <h2>Paused</h2>
      {#if room.resumeSeconds}
        Resuming in {room.resumeSeconds}
      {:else if host}
        <button class="primary" onclick={() => send({action: Action.RESUME}).catch(() => {})}>Resume</button>
      {:else}
        Waiting for the host to resume.
      {/if}
    </div>
  {/if}
  <button class="icon open" aria-label="Open menu" aria-haspopup="dialog" onclick={() => menu = true}><Menu /></button>
</main>

{#if menu}
  {#key room.host}
    <MatchMenu {room} {device} {send} close={() => menu = false} />
  {/key}
{/if}

<style>
  main {
    --rail: min(32vw, clamp(158px, 18vw, 248px));
    --size: min(100dvh - 16px, 100vw - 2 * var(--rail));
    position: relative; display: grid; place-items: center; width: 100%; height: 100dvh;
    overflow: hidden; user-select: none; -webkit-user-select: none; overscroll-behavior: none;
    font-variant-numeric: tabular-nums;
  }
  .field { touch-action: none; -webkit-touch-callout: none; }
  .compact { --size: min(100dvh, 100vw); }
  .touch { --size: min(100dvh, 100vw - 112px); }
  .controller { --size: 0px; }
  canvas, .replacement, button.toggle { position: absolute; width: var(--size); height: var(--size); touch-action: none; }
  canvas { background: black; }
  .concealed { visibility: hidden; }
  aside { position: absolute; right: 0; width: var(--rail); padding: 0 clamp(8px, 1.5vw, 24px); max-height: 100%; overflow: auto; }
  .board { width: 100%; text-align: left; }
  strong { display: block; font-size: clamp(1.05rem, 1.65vw, 1.55rem); letter-spacing: -.035em; }
  p, small { color: var(--muted); margin: 0; }
  ol { margin: .8rem 0 0; padding: 0; list-style: none; border-top: 1px solid var(--line); }
  li { display: flex; gap: .55rem; align-items: center; min-height: 2.75rem; }
  .name { flex: 1; min-width: 0; overflow-wrap: anywhere; font-weight: 600; }
  li b { font-size: 1.2em; }
  .swatch { width: .75rem; height: .75rem; border-radius: 50%; flex-shrink: 0; }
  .out { color: var(--muted); }
  .out .name { font-weight: 400; }
  .summary { width: min(100%, 30rem); max-height: 100%; padding: 2rem 1rem; text-align: center;
    display: grid; gap: 1rem; justify-items: center; overflow: auto; }
  .summary .board { background: var(--surface); padding: 1.25rem; border-radius: 14px; }
  h1 { font-size: clamp(1.7rem, 4vw, 2.6rem); letter-spacing: -.055em; line-height: 1.15; overflow-wrap: anywhere; }
  h2 { font-size: 1.25rem; letter-spacing: -.03em; }
  .summary button { width: 100%; }
  .replacement { display: grid; place-items: center; padding: 0 .75rem; }
  .replacement .board { max-width: 24rem; }
  .controller .replacement, .controller button.toggle { width: 100%; height: 100%; }
  button.toggle, button.toggle:not(:disabled):hover { background: transparent; padding: 0; border: 0; border-radius: 0; outline-offset: -3px; }
  .warmup, .pause, .result, .rotation, .watching {
    position: absolute; pointer-events: none; text-align: center; background: #0b0c11ec; border-radius: 12px;
  }
  .warmup { color: var(--muted); padding: .5rem 1rem; }
  .warmup b { display: block; font-size: clamp(2rem, 8vmin, 5rem); line-height: 1; color: var(--fg); }
  .result, .rotation { display: flex; align-items: center; gap: 1rem; padding: .5rem 1rem; font-weight: 650; }
  .result { top: max(1rem, (100% - var(--size)) / 2 + 1rem); max-width: 90%; overflow-wrap: anywhere; background: black; }
  .controller .result { top: 1rem; }
  .result b { font-size: 1.5rem; color: var(--accent); }
  .watching { bottom: .75rem; padding: .4rem .8rem; font-size: .9rem; }
  main:not(.compact) .watching { left: .5rem; max-width: calc(var(--rail) - 1rem); }
  .watching small { margin-left: .5rem; }
  .rotation { display: none; top: .75rem; gap: .5rem; font-size: .9rem; }
  .pause { padding: 1.25rem 2rem; display: grid; gap: .65rem; background: var(--surface); border: 1px solid var(--line); }
  .pause button { pointer-events: auto; }
  .open { position: absolute; left: max(.4rem, env(safe-area-inset-left)); top: max(.4rem, env(safe-area-inset-top)); }
  @media (orientation: portrait) {
    .rotation { display: flex; }
    .controller .result { top: 4.5rem; }
  }
  @media (max-height: 470px), (max-width: 520px) {
    ol { margin-top: .35rem; }
    li { min-height: clamp(21px, 8dvh, 32px); font-size: .88rem; }
    .summary { padding-block: 1rem; gap: .6rem; }
    .summary .board { padding: .8rem; }
  }
  @media (max-width: 580px) {
    .summary { padding-top: 4rem; }
    .touch .replacement, .touch .replacement + button.toggle { width: 100%; height: 100%; }
  }
</style>
