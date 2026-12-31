<script lang="ts">
  import { Bot, Crown, LogOut, Menu, MonitorSmartphone, Play, Plus, SlidersHorizontal } from '@lucide/svelte';
  import HowToPlay from '../HowToPlay.svelte';
  import MatchMenu from '../play/MatchMenu.svelte';
  import { Action, Mode, Phase, type RoomState, type Rule } from '../wire/arena_pb';
  import type { Send } from '../client';
  import Devices from './Devices.svelte';
  import Invite from './Invite.svelte';
  import PlayerRow from './PlayerRow.svelte';
  import Settings from './Settings.svelte';
  import { canStart, isComputer, needsKeys } from './helpers';

  let { room, device, rules, send }: {
    room: RoomState;
    device: number;
    rules: Rule[];
    send: Send;
  } = $props();

  const host = $derived(room.host === device);
  const lobby = $derived(room.phase === Phase.LOBBY);
  const mode = $derived(room.devices.find(d => d.id === device)!.mode);
  const local = $derived(room.players.find(p => p.device === device));
  const space = $derived(room.players.length < 8);
  const canAdd = $derived(space && (!local || (lobby && mode === Mode.KEYBOARD)));
  const canAddComputer = $derived(host && lobby && space &&
    room.players.reduce((count, p) => count + Number(isComputer(p)), 0) < 7);
  let page = $state<'room' | 'devices' | 'settings'>('room');
  let adding = $state<Action>();
  let closing = $state(false);
  let menu = $state(false);

  function add(action: Action.ADD | Action.ADD_COMPUTER) {
    adding = action;
    send({ action }).catch(() => {}).finally(() => { adding = undefined; });
  }

  function open(next: typeof page) {
    page = next;
    closing = false;
    window.scrollTo(0, 0);
  }
</script>

<div class="room">
  <header>
    <h1>Achtung, der Klon!</h1>
    {#if host}<span class="host"><Crown size={16}/> Host</span>{/if}
    <div class="actions">
      <HowToPlay />
      {#if !lobby && host}
        <button class="icon quiet" aria-label="Open menu" onclick={() => menu = true}><Menu /></button>
      {/if}
      <button class="quiet" onclick={() => send({ action: Action.LEAVE }).catch(() => {})}>
        <LogOut size={17}/> Leave room
      </button>
    </div>
  </header>
  {#if !lobby && host && menu}
    <MatchMenu {room} {device} {send} close={() => menu = false} />
  {/if}
  {#if room.paused}<p class="paused" role="status">Paused</p>{/if}
  {#if page === 'settings' && lobby && room.settings}
    {#key host}
      <Settings settings={room.settings} {rules} {host} {send} close={() => open('room')} />
    {/key}
  {:else if page === 'devices' && lobby}
    <Devices {room} {device} {send} close={() => open('room')} />
  {:else}
    <main class={{ late: !lobby }}>
      <section aria-label="Players">
        {#if host && lobby}
          <button class="primary start" disabled={!canStart(room)} onclick={() => send({ action: Action.START }).catch(() => {})}>
            <Play size={16} fill="currentColor"/> Start match
          </button>
        {:else if !lobby && local && !needsKeys(local, room)}
          <p role="status">Joining next round</p>
        {:else if !local && !canAdd}
          <p role="status">Room is full</p>
        {/if}
        <div class="heading">
          <h2>Players <span>{room.players.length}/8</span></h2>
          <div class="tools">
            {#if canAdd}
              <button class="icon add" aria-label="Add player" title="Add player"
                disabled={adding !== undefined} onclick={() => add(Action.ADD)}>
                <Plus size={23} strokeWidth={2.25}/>
              </button>
            {/if}
            {#if canAddComputer}
              <button class="computer" aria-label="Add computer" title="Add computer"
                disabled={adding !== undefined} onclick={() => add(Action.ADD_COMPUTER)}>
                <Bot size={18}/> Computer
                <span class="plus"><Plus size={15}/></span>
              </button>
            {/if}
          </div>
        </div>
        {#if mode === Mode.KEYBOARD && local}
          <div class="columns" aria-hidden="true"><span>Left</span><span>Right</span></div>
        {/if}
        <ul>
          {#each room.players as player (player.id)}
            <PlayerRow {room} {player} {device} {send} autoBind={adding === Action.ADD} />
          {/each}
        </ul>
      </section>
      {#if lobby}
        <aside>
          <Invite code={room.code} />
          <nav aria-label="Room controls">
            <button onclick={() => open('settings')} disabled={!room.settings || !rules.length}>
              <SlidersHorizontal size={18}/> Match settings
            </button>
            <button onclick={() => open('devices')}><MonitorSmartphone size={18}/> Devices</button>
          </nav>
          {#if host}
            {#if closing}
              <p>Close this room for everyone?</p>
              <button class="danger" onclick={() => send({ action: Action.CLOSE }).catch(() => {})}>Confirm close</button>
              <button class="quiet" onclick={() => closing = false}>Cancel</button>
            {:else}
              <button class="quiet danger close" onclick={() => closing = true}>Close room</button>
            {/if}
          {/if}
        </aside>
      {/if}
    </main>
  {/if}
</div>

<style>
  .room { max-width: 1160px; margin: auto; padding: 0 clamp(1rem, 3.8vw, 3rem) 2rem; }
  header, .actions, .heading, .host { display: flex; align-items: center; }
  header { gap: .9rem; flex-wrap: wrap; padding: 1.15rem 0; border-bottom: 1px solid var(--line); margin-bottom: clamp(1rem, 4vw, 2.8rem); }
  h1 { font-size: clamp(1.25rem, 3.4vw, 2rem); font-weight: 900; line-height: 1.05; letter-spacing: -.065em; }
  .actions { margin-left: auto; gap: .45rem; }
  .host { gap: .35rem; font-size: .88rem; font-weight: 650; }
  .host, .paused { color: var(--accent); }
  .paused { font-size: 1.2rem; font-weight: 750; text-align: center; }
  main { display: grid; grid-template-columns: minmax(0, 1fr) clamp(315px, 35%, 390px); gap: clamp(1.5rem, 6vw, 5rem); }
  main.late { display: block; max-width: 620px; margin: auto; }
  section { min-width: 0; container-type: inline-size; --keys: clamp(180px, 42cqw, 245px); }
  .start { margin-bottom: clamp(1rem, 3vw, 2rem); }
  .heading { justify-content: space-between; flex-wrap: wrap; gap: .4rem .5rem; margin-bottom: .7rem; }
  .tools { display: flex; align-items: center; gap: .35rem; margin-left: auto; }
  h2 { font-size: clamp(1.3rem, 3vw, 1.75rem); line-height: 1.2; letter-spacing: -.05em; font-weight: 810; }
  h2 span { color: var(--muted); font-size: 1rem; letter-spacing: 0; font-weight: 540; margin-left: .3rem; }
  .add { border-color: var(--accent); background: transparent; color: var(--accent); }
  .add:not(:disabled):hover { background: color-mix(in srgb, var(--accent) 15%, transparent); border-color: var(--accent); }
  .computer { gap: .35rem; padding-inline: .65rem; font-size: .88rem; }
  .plus { display: inline-flex; color: var(--accent); }
  .columns { display: grid; grid-template-columns: 1fr 1fr; gap: .5rem; width: var(--keys); margin: 0 calc(44px + .4rem) .4rem auto;
    text-align: center; font-size: .8rem; color: var(--muted); }
  ul { list-style: none; padding: 0; margin: 0; border-bottom: 1px solid var(--line); }
  aside { align-self: start; padding: clamp(1rem, 2vw, 1.5rem); background: var(--surface); border-radius: 18px; }
  nav { display: flex; flex-wrap: wrap; gap: .5rem; margin-top: 1rem; }
  nav button { flex: auto; padding-inline: .55rem; background: var(--raised); font-size: .92rem; }
  aside p { font-size: .87rem; margin-block: 1rem .5rem; }
  .close { margin: .75rem 0 0 -.85rem; }
  @container (max-width: 440px) {
    .columns, .plus { display: none; }
    .computer { padding-inline: .45rem; gap: .25rem; font-size: .82rem; }
  }
  @media (max-width: 800px) {
    main { grid-template-columns: 1fr; }
    aside { max-width: 510px; width: 100%; justify-self: center; }
    header { padding-block: .6rem; gap: .65rem; }
    .actions button { font-size: .9rem; padding-inline: .2rem; }
  }
  @media (max-width: 560px) {
    header { gap: .2rem .65rem; padding-top: 1rem; }
    .actions { width: 100%; justify-content: space-between; }
  }
  @media (max-height: 520px) and (min-width: 620px) {
    header { padding-block: .3rem; margin-bottom: .7rem; }
    h1 { font-size: 1.35rem; }
    h2 { font-size: 1.25rem; }
    main { gap: 1rem; grid-template-columns: minmax(0, 1fr) 274px; }
    aside { padding: .75rem; }
    .start { margin-bottom: .7rem; }
    .heading { margin-bottom: .4rem; }
  }
</style>
