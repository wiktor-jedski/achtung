<script lang="ts">
  import { onMount } from 'svelte';
  import { ArrowLeft, ArrowRight, Bot, Check, WifiOff, X } from '@lucide/svelte';
  import { Action, Mode, Phase, type Player, type RoomState } from '../wire/arena_pb';
  import { colors, colorNames } from '../palette';
  import type { Send } from '../client';
  import { isComputer, needsKeys, readableKey } from './helpers';

  let { room, player, device, send, autoBind }: {
    room: RoomState;
    player: Player;
    device: number;
    send: Send;
    autoBind: boolean;
  } = $props();

  const sides = ['leftKey', 'rightKey'] as const;
  type Side = typeof sides[number];
  type Field = Side | 'name' | 'color';
  const computer = $derived(isComputer(player));
  const host = $derived(room.host === device);
  const owner = $derived(room.devices.find(d => d.id === player.device));
  const own = $derived(device === player.device);
  const editable = $derived(own || (computer && host && room.phase === Phase.LOBBY));
  const keyboard = $derived(own && owner?.mode === Mode.KEYBOARD);
  const rowId = $props.id();
  const buttons: Partial<Record<Side, HTMLButtonElement>> = {};
  let active = $state<Side>();
  let draft = $state<string>();
  let pending = $state<Partial<Pick<Player, Field>>>({});
  let problem = $state<{ field: Field; text: string }>();
  const color = $derived(pending.color ?? player.color);

  // Each field can change again before its previous update returns.
  async function save<K extends Field>(field: K, value: Player[K]) {
    problem = undefined;
    if (value === (pending[field] ?? player[field])) return;
    pending[field] = value;
    try {
      await send({ action: Action.EDIT, player: player.id, [field]: value });
    } catch (error) {
      if (pending[field] === value) problem = { field, text: (error as Error).message };
    } finally {
      if (pending[field] === value) delete pending[field];
    }
  }

  function commitName() {
    if (draft === undefined) return;
    const name = draft.trim();
    draft = undefined;
    if (!name) problem = { field: 'name', text: 'Enter a name.' };
    else if (room.players.some(p => p.id !== player.id && p.name.toLowerCase() === name.toLowerCase())) {
      problem = { field: 'name', text: 'That name is in use.' };
    } else void save('name', name);
  }

  function capture(side: Side) {
    problem = undefined;
    active = side;
    buttons[side]!.focus();
  }

  function bindKey(event: KeyboardEvent, side: Side) {
    if (active !== side) return;
    event.preventDefault();
    if (event.repeat) return;
    const key = event.code;
    const other = side === 'leftKey' ? 'rightKey' : 'leftKey';
    if (key === 'Escape') {
      problem = undefined;
      active = undefined;
    } else if (!key || key === 'Unidentified') {
      problem = { field: side, text: 'Choose a physical key.' };
    } else if (key === (pending[other] ?? player[other]) || room.players.some(p =>
      p.device === device && p.id !== player.id && (p.leftKey === key || p.rightKey === key))) {
      problem = { field: side, text: `${readableKey(key)} is in use. Choose another key.` };
    } else {
      void save(side, key);
      if (side === 'leftKey' && !(pending.rightKey ?? player.rightKey)) capture('rightKey');
      else active = undefined;
    }
  }

  onMount(() => {
    if (autoBind && keyboard) capture('leftKey');
  });
</script>

<li aria-label={player.name}>
  <div class="row">
    {#if editable}
      <button class="quiet icon color" aria-label={`Color for ${player.name}`}
        title={colorNames[color]} popovertarget={rowId}>
        <i style:--swatch={colors[color]}></i>
      </button>
      <div id={rowId} popover="auto" class="palette" role="group" aria-label="Player color">
        {#each colorNames as label, id (label)}
          {#if id}
            {const taken = $derived(room.players.some(p => p.id !== player.id && p.color === id))}
            <button class="icon quiet color" aria-label={label} title={label} aria-pressed={id === color}
              popovertarget={rowId} popovertargetaction="hide" disabled={taken} onclick={() => save('color', id)}>
              <i style:--swatch={colors[id]}>
                {#if taken}<X size={15}/>{:else if id === color}<Check size={16} strokeWidth={3}/>{/if}
              </i>
            </button>
          {/if}
        {/each}
      </div>
      <input type="text" aria-label="Name" maxlength="16" autocomplete="off" spellcheck="false"
        value={draft ?? pending.name ?? player.name} aria-invalid={problem?.field === 'name'}
        onfocus={event => event.currentTarget.select()}
        oninput={event => { draft = event.currentTarget.value; problem = undefined; }}
        onblur={commitName} onkeydown={event => {
          if (event.isComposing || (event.key !== 'Enter' && event.key !== 'Escape')) return;
          event.preventDefault();
          if (event.key === 'Escape') draft = undefined;
          event.currentTarget.blur();
        }} />
    {:else}
      <i title={colorNames[color]} style:--swatch={colors[color]}></i>
      <strong>{player.name}</strong>
    {/if}
    {#if computer}
      <span class="computer" role="img" aria-label="Computer" title="Computer"><Bot size={18}/></span>
    {:else if keyboard}
      <div class="keys">
        {#each sides as side (side)}
          {const code = $derived(pending[side] ?? player[side])}
          {const direction = side === 'leftKey' ? 'Left' : 'Right'}
          <button bind:this={buttons[side]} class={{ active: active === side, invalid: !code || problem?.field === side }}
            aria-label={`${direction} key for ${player.name}`} aria-pressed={active === side}
            aria-describedby={`${rowId}-${side}`} onclick={() => capture(side)}
            onkeydown={event => bindKey(event, side)} onblur={() => { if (active === side) active = undefined; }}>
            {#if side === 'leftKey'}<ArrowLeft size={15}/>{:else}<ArrowRight size={15}/>{/if}
            <span id={`${rowId}-${side}`}>{active === side ? 'Press key' : code ? readableKey(code) : '—'}</span>
          </button>
        {/each}
      </div>
    {:else if !owner?.connected}
      <small><WifiOff size={15}/> Disconnected</small>
    {:else if needsKeys(player, room)}
      <small>Missing keys</small>
    {/if}
    {#if own || host}
      <button class="icon quiet remove" aria-label={`Remove ${player.name}`} title="Remove player"
        onclick={() => send({ action: Action.REMOVE, player: player.id }).catch(() => {})}><X size={19}/></button>
    {/if}
  </div>
  {#if problem}<p role="alert">{problem.text}</p>{/if}
</li>

<style>
  li { border-top: 1px solid var(--line); padding-block: .55rem; }
  .row { display: grid; align-items: center; grid-template-columns: 44px minmax(0, 1fr) auto 44px; gap: .4rem; }
  .color { color: black; border-radius: 50%; }
  i { display: grid; place-items: center; width: 23px; height: 23px; border-radius: 50%; background: var(--swatch); justify-self: center; }
  .palette { padding: .4rem; border: 1px solid var(--line); border-radius: 14px; background: var(--surface); }
  .palette:popover-open { display: grid; grid-template-columns: repeat(4, 44px); }
  .palette i { width: 30px; height: 30px; }
  @supports (position-area: bottom span-right) {
    .palette { margin: .25rem 0; position-area: bottom span-right; position-try-fallbacks: flip-block; }
  }
  input[type=text], strong { padding-inline: .5rem; font-weight: 650; font-size: 1rem; letter-spacing: -.02em; }
  strong { overflow-wrap: anywhere; }
  input[type=text] { width: 100%; background: transparent; border-color: transparent; text-overflow: ellipsis; }
  input[type=text]:hover, input[type=text]:focus { background: var(--surface); border-color: var(--line); }
  .keys { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: .5rem; width: var(--keys); }
  .keys button { font-size: .86rem; padding: .35rem; border-radius: 7px; border-bottom-width: 3px; }
  .keys :global(svg) { display: none; flex-shrink: 0; }
  .keys span { overflow-wrap: anywhere; }
  input[aria-invalid=true], .keys button.invalid { border-color: var(--danger); }
  .keys button.active { outline: none; border-color: var(--accent); color: var(--accent); }
  .remove { grid-column: 4; color: var(--muted); }
  .remove:hover { color: var(--danger); }
  small { display: flex; align-items: center; gap: .3rem; color: var(--danger); }
  .computer { display: inline-flex; color: var(--muted); padding-inline: .5rem; }
  p { color: var(--danger); font-size: .88rem; margin: .25rem 0 .25rem 3.5rem; }
  @container (max-width: 440px) {
    .row { gap: .2rem; }
    .remove { grid-row: 1; }
    .keys, small { grid-column: 2 / -1; width: auto; }
    .keys :global(svg) { display: block; }
    small { grid-row: 2; padding-left: .5rem; }
  }
</style>
