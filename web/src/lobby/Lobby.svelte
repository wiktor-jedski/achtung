<script lang="ts">
  import { Check, Crown, LogOut, Menu, MonitorSmartphone, Pencil, Play, Plus, SlidersHorizontal, X } from '@lucide/svelte';
  import MatchMenu from '../play/MatchMenu.svelte';
  import { Action, Mode, Phase, type RoomState, type Rule } from '../wire/arena_pb';
  import type { Send, Steer } from '../client';
  import { hasWebGL } from '../capabilities';
  import { colors, colorNames } from '../palette';
  import Devices from './Devices.svelte';
  import Invite from './Invite.svelte';
  import PlayerEditor from './PlayerEditor.svelte';
  import Settings from './Settings.svelte';
  import TouchReady from './TouchReady.svelte';
  import { modeLabel, readableKey } from './helpers';

  let { room, device, rules, send, steer, capturing = $bindable(false) }: {
    room: RoomState;
    device: number;
    rules: Rule[];
    send: Send;
    steer: Steer;
    capturing?: boolean;
  } = $props();

  const roles = [Mode.KEYBOARD, Mode.TOUCH, Mode.CONTROLLER, Mode.SPECTATOR];
  const host = $derived(room.host === device);
  const lobby = $derived(room.phase === Phase.LOBBY);
  const mode = $derived(room.devices.find(d => d.id === device)!.mode);
  const local = $derived(room.players.filter(p => p.device === device));
  const full = $derived(room.players.length >= 8);
  const connected = $derived(room.players.filter(p => room.devices.some(d => p.device === d.id && d.connected)));
  const ready = $derived(room.players.filter(p => p.ready).length);
  const canStart = $derived(connected.length >= 2 && ready === room.players.length);
  let page = $state<'room' | 'devices' | 'settings'>('room');
  let editor = $state<'add' | number>();
  const selected = $derived(local.find(p => p.id === editor));
  const adding = $derived(!local.length || (mode === Mode.KEYBOARD && editor === 'add'));
  let changing = $state(false);
  let missing = $state(false);
  let closing = $state(false);
  let menu = $state(false);

  function changeRole(select: HTMLSelectElement) {
    const next = Number(select.value) as Mode;
    select.value = String(mode);
    missing = next !== Mode.CONTROLLER && !hasWebGL();
    if (missing) return;
    changing = true;
    send({ action: Action.ROLE, mode: next }).catch(() => {}).finally(() => { changing = false; });
  }

  function open(next: typeof page) {
    page = next;
    closing = false;
    editor = undefined;
    window.scrollTo(0, 0);
  }
</script>

<div class="room">
  <header>
    <h1>Achtung, der Klon</h1>
    {#if host}<span class="host"><Crown size={16} /> Host</span>{/if}
    {#if !lobby && host}
      <button class="icon quiet" aria-label="Open menu" onclick={() => menu = true}><Menu /></button>
    {/if}
    <button class="quiet leave" onclick={() => send({ action: Action.LEAVE }).catch(() => {})}>
      <LogOut size={17} /> Leave room
    </button>
  </header>
  {#if !lobby && host && menu}
    <MatchMenu {room} {device} {send} close={() => menu = false} />
  {/if}
  {#if room.paused}
    <p class="paused" role="status">Paused{room.resumeSeconds ? ` • Resuming in ${room.resumeSeconds}` : ''}</p>
  {/if}
  {#if page === 'settings' && lobby && room.settings}
    {#key host}
      <Settings settings={room.settings} {rules} {host} {send} close={() => open('room')} />
    {/key}
  {:else if page === 'devices' && lobby}
    <Devices {room} {device} {send} close={() => open('room')} />
  {:else}
    <main class={{ late: !lobby }}>
      <div class="team">
        <section class="setup" aria-label="Player setup">
          <div class="heading">
            <h2>{!lobby ? 'Join the match' : selected ? 'Edit player' : mode !== Mode.SPECTATOR && adding ? 'Set up player' : 'This device'}</h2>
            {#if !local.length}
              <select aria-label="Device role" value={mode} disabled={changing || capturing} onchange={event => changeRole(event.currentTarget)}>
                {#each roles as role (role)}
                  <option value={role}>{role === Mode.SPECTATOR ? 'Watch' : modeLabel(role)}</option>
                {/each}
              </select>
            {:else if mode === Mode.KEYBOARD && !adding && !selected && !full}
              <button onclick={() => editor = 'add'}><Plus size={17} /> Add another player</button>
            {:else if !selected && !adding}
              <span>{modeLabel(mode)}</span>
            {/if}
          </div>
          {#if missing}<p role="alert">WebGL 2 is unavailable. Use Controller to play on another display.</p>{/if}
          {#if !lobby}
            <p>{room.phase === Phase.WAITING ? 'The next round starts when two players are connected.' : 'Watch this round and play from the next one.'} No ready check is needed.</p>
            {#if host && room.paused && !room.resumeSeconds}
              <button onclick={() => send({ action: Action.RESUME }).catch(() => {})}>Resume match</button>
            {/if}
          {/if}
          {#if selected || (mode !== Mode.SPECTATOR && adding && !full)}
            {#key `${mode}:${selected?.id ?? 'new'}`}
              <PlayerEditor players={room.players} {device} {mode} player={selected} {send}
                bind:capturing done={() => editor = undefined} />
            {/key}
          {:else if mode === Mode.SPECTATOR}
            <p>Display only. Choose a different role to play on this device.</p>
          {:else if !local.length}
            <p>The room has 8 players. Choose Watch to join as a spectator.</p>
          {:else if mode === Mode.KEYBOARD}
            <p>Hold both keys together to get ready. Each player must confirm.</p>
          {:else}
            {#key local[0].id}<TouchReady player={local[0]} {steer} />{/key}
          {/if}
        </section>
        {#if lobby}
          <section aria-label="Players">
            <div class="heading">
              <h2>Players <span>{room.players.length}/8</span></h2>
              {#if host}
                <button class="primary" disabled={!canStart || capturing} onclick={() => send({ action: Action.START }).catch(() => {})}>
                  <Play size={16} fill="currentColor" /> Start match
                </button>
              {/if}
            </div>
            <p role="status">
              {#if connected.length < 2}At least two connected players are needed.
              {:else if !canStart}{ready} of {room.players.length} players ready.
              {:else if host}All players ready.
              {:else}All players ready. Waiting for the host to start.{/if}
            </p>
            <ul>
              {#each room.players as player (player.id)}
                {const own = $derived(player.device === device)}
                {const online = $derived(connected.includes(player))}
                <li>
                  <i title={colorNames[player.color]} style:--trail={colors[player.color]}></i>
                  <div class="identity">
                    <strong>{player.name}</strong>
                    {#if own && player.leftKey}
                      <div class="keys"><kbd>{readableKey(player.leftKey)}</kbd><kbd>{readableKey(player.rightKey)}</kbd></div>
                    {:else}<small>{own ? 'This device' : `Device ${player.device}`}</small>{/if}
                  </div>
                  <span class={['status', online && player.ready && 'ready']}>
                    {#if !online}Disconnected{:else if player.ready}<Check size={16} /> Ready{:else}Not ready{/if}
                  </span>
                  <div class="tools">
                    {#if own}
                      <button class="quiet icon" aria-label={`Edit ${player.name}`} title="Edit player"
                        onclick={() => { editor = player.id; window.scrollTo(0, 0); }}><Pencil size={17} /></button>
                    {/if}
                    {#if own || host}
                      <button class="quiet icon danger" aria-label={`Remove ${player.name}`} title="Remove player"
                        onclick={() => send({ action: Action.REMOVE, player: player.id }).catch(() => {})}><X size={19} /></button>
                    {/if}
                  </div>
                </li>
              {/each}
            </ul>
          </section>
        {/if}
      </div>
      {#if lobby}
        <aside>
          <Invite code={room.code} />
          {#if local.length}
            <p>To change this device’s role, remove its {local.length === 1 ? 'player' : 'players'} first.</p>
          {/if}
          <nav aria-label="Room controls">
            <button onclick={() => open('settings')} disabled={!room.settings || !rules.length}>
              <SlidersHorizontal size={18} /> Match settings
            </button>
            <button onclick={() => open('devices')}><MonitorSmartphone size={18} /> Devices</button>
          </nav>
          {#if room.settings}
            <p>First to {room.settings.values.target}, win by {room.settings.values.lead}.
              Pickups {room.settings.pickups ? 'on' : 'off'}.</p>
          {/if}
          {#if host}
            {#if closing}
              <p>Close this room for everyone?</p>
              <button class="danger" onclick={() => send({ action: Action.CLOSE }).catch(() => {})}>Confirm close</button>
              <button class="quiet" onclick={() => closing = false}>Cancel</button>
            {:else}
              <button class="quiet danger" onclick={() => closing = true}>Close room</button>
            {/if}
          {/if}
        </aside>
      {/if}
    </main>
  {/if}
</div>

<style>
  .room { max-width: 1160px; margin: auto; padding: 0 clamp(1rem, 3.8vw, 3rem) 2rem; }
  header, .heading, li, .tools, .keys, .status, .host { display: flex; align-items: center; }
  header { gap: .9rem; padding: 1.15rem 0; border-bottom: 1px solid var(--line); margin-bottom: clamp(1rem, 4vw, 2.8rem); }
  h1 { font-size: clamp(1.25rem, 3.4vw, 2rem); font-weight: 900; line-height: 1.05; letter-spacing: -.065em; }
  .leave { margin-left: auto; flex-shrink: 0; }
  .host, .status { gap: .35rem; font-size: .88rem; font-weight: 650; }
  .host, .paused, .ready { color: var(--accent); }
  .paused { font-size: 1.2rem; font-weight: 750; text-align: center; }
  main { display: grid; grid-template-columns: minmax(0, 1fr) clamp(315px, 35%, 390px); gap: clamp(1.5rem, 6vw, 5rem); }
  main.late { display: block; max-width: 620px; margin: auto; }
  .heading { flex-wrap: wrap; justify-content: space-between; gap: .5rem; margin-bottom: .85rem; }
  h2 { font-size: clamp(1.3rem, 3vw, 1.75rem); line-height: 1.2; letter-spacing: -.05em; font-weight: 810; }
  h2 span { font-size: 1rem; letter-spacing: 0; font-weight: 540; margin-left: .3rem; }
  p, span, small { color: var(--muted); }
  p { margin: .55rem 0 1rem; line-height: 1.45; font-size: .93rem; }
  p[role=alert] { color: var(--danger); }
  .setup { margin-bottom: 2rem; }
  .team { min-width: 0; }
  ul { padding: 0; margin: 0; }
  li { border-top: 1px solid var(--line); gap: .7rem; padding-block: .7rem; }
  i { width: 9px; height: 36px; border-radius: 6px; background: var(--trail); align-self: center; flex-shrink: 0; }
  i::before { content: ''; display: block; width: 9px; height: 9px; border-radius: 50%; background: white; }
  .identity { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  strong { display: block; font-size: 1.1rem; letter-spacing: -.02em; }
  .keys { flex-wrap: wrap; gap: .35rem; margin-top: .22rem; }
  kbd { font: 600 .8rem/1.35 'Inter Variable', sans-serif; text-align: center; min-width: 1.55rem;
    border: 1px solid var(--line); border-bottom-width: 2px; padding: .08rem .36rem; background: var(--surface); border-radius: 5px; }
  .tools:empty { display: none; }
  aside { align-self: start; padding: clamp(1rem, 2vw, 1.5rem); background: var(--surface); border-radius: 18px; }
  nav { display: flex; flex-wrap: wrap; gap: .5rem; margin-top: 1rem; }
  nav button { flex: auto; padding-inline: .55rem; background: var(--raised); font-size: .92rem; }
  aside p { font-size: .87rem; margin-block: 1rem .5rem; }
  aside button.quiet:only-of-type { margin-left: -.85rem; }
  @media (max-width: 800px) {
    main { grid-template-columns: 1fr; }
    aside { max-width: 510px; width: 100%; justify-self: center; }
    .setup { margin-bottom: 1.25rem; }
    header { padding-block: .6rem; gap: .65rem; }
    .leave { font-size: .9rem; padding-inline: .2rem; }
    .heading button { font-size: .9rem; padding-inline: .7rem; }
  }
  @media (max-width: 460px) {
    header { flex-wrap: wrap; gap: .15rem .65rem; }
    .host { order: 1; flex-basis: 100%; }
    li { gap: .45rem; }
    .status { font-size: .8rem; }
    .tools button { width: 39px; }
  }
  @media (max-height: 520px) and (min-width: 620px) {
    header { padding-block: .3rem; margin-bottom: .7rem; }
    h1 { font-size: 1.35rem; }
    h2 { font-size: 1.25rem; }
    main { gap: 1rem; grid-template-columns: minmax(0, 1fr) 274px; }
    aside { padding: .75rem; }
    .setup { margin-bottom: .7rem; }
    .heading { margin-bottom: .4rem; }
    li { padding-block: .35rem; }
  }
</style>
