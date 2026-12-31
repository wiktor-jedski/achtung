<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import { Check, Keyboard, Shuffle, X } from '@lucide/svelte';
  import { Action, Mode, type Player } from '../wire/arena_pb';
  import { colors, colorNames } from '../palette';
  import type { Send } from '../client';
  import { nextDefaultName, readableKey } from './helpers';

  let { players, device, mode, player, send, done, capturing = $bindable(false) }: {
    players: Player[];
    device: number;
    mode: Mode;
    player?: Player;
    send: Send;
    done: () => void;
    capturing?: boolean;
  } = $props();

  const group = $props.id();
  const keyboard = $derived(mode === Mode.KEYBOARD);
  const defaultName = $derived(nextDefaultName(players));
  const others = $derived(players.filter(p => p.id !== player?.id));
  const initial = untrack(() => player);
  let name = $state(initial?.name ?? '');
  let color = $state(initial?.color ?? 0);
  let leftKey = $state(initial?.leftKey ?? '');
  let rightKey = $state(initial?.rightKey ?? '');
  let first = $state('');
  let error = $state('');
  let saving = $state(false);
  const taken = $derived(others.some(p => p.color === color));
  const duplicate = $derived(others.some(p => p.name.toLowerCase() === name.trim().toLowerCase()));
  const bound = $derived(!keyboard || !!(leftKey && rightKey));
  const blocked = $derived(saving || capturing || taken || duplicate || !bound);

  function capture(active: boolean) {
    capturing = active;
    first = '';
    error = '';
  }

  function keydown(event: KeyboardEvent) {
    if (!capturing) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    if (event.repeat) return;
    const code = event.code;
    if (code === 'Escape') return capture(false);
    if (!code || code === 'Unidentified') {
      error = 'Choose a physical key.';
    } else if (first === code) {
      error = 'Use a different key for each direction.';
    } else if (others.some(p => p.device === device && (p.leftKey === code || p.rightKey === code))) {
      error = `${readableKey(code)} is in use on this keyboard. Choose another key.`;
    } else if (!first) {
      first = code;
      error = '';
    } else {
      leftKey = first;
      rightKey = code;
      capture(false);
    }
  }

  onDestroy(() => { capturing = false; });

  function submit(event: SubmitEvent) {
    event.preventDefault();
    if (blocked) return;
    saving = true;
    send({ action: player ? Action.EDIT : Action.ADD, player: player?.id ?? 0,
      name: name.trim(), color, leftKey, rightKey })
      .then(done).catch(() => { saving = false; });
  }
</script>

<svelte:window onkeydown={keydown} onblur={() => capture(false)} />

<form onsubmit={submit} aria-label={player ? `Edit ${player.name}` : 'New player'}>
  {#if keyboard}
    <div class="controls">
      <span>Left <kbd>{readableKey(capturing ? first : leftKey)}</kbd></span>
      <span>Right <kbd>{readableKey(capturing ? '' : rightKey)}</kbd></span>
      <button type="button" class={{ primary: !bound && !capturing }} disabled={saving} onclick={() => capture(!capturing)}>
        <Keyboard size={18} /> {capturing ? 'Cancel capture' : leftKey ? 'Rebind keys' : 'Bind keys'}
      </button>
    </div>
    {#if capturing}
      <p role="status">{first ? 'Press the right key' : 'Press the left key'}. Escape cancels.</p>
      {#if error}<p role="alert">{error}</p>{/if}
    {:else if !bound}
      <p class="hint">Bind the left key, then the right key. Next, choose a name and color.</p>
    {/if}
  {/if}
  {#if bound}
    <label class="name">Name
      <input type="text" placeholder={defaultName} autocomplete="off" required={!!player}
        bind:value={name} maxlength="16" aria-invalid={duplicate} disabled={capturing} />
    </label>
    {#if duplicate}<p role="alert">That name is in use.</p>{/if}
    <fieldset disabled={capturing}>
      <legend>Color <span>{color === 0 ? 'Automatic' : colorNames[color]}</span></legend>
      <div class="palette">
        {#each colorNames as label, id (label)}
          {const unavailable = $derived(others.some(p => p.color === id))}
          {#if id || !player}
            <label class="swatch" title={unavailable ? `${label} (in use)` : label} style:--swatch={colors[id]}>
              <input type="radio" name={group} aria-label={label} value={id} disabled={unavailable} bind:group={color} />
              {#if !id}<Shuffle size={16} />{:else if unavailable}<X size={15} />{:else if color === id}<Check size={18} strokeWidth={3} />{/if}
            </label>
          {/if}
        {/each}
      </div>
    </fieldset>
    {#if taken}<p role="alert">This color is in use. Choose another.</p>{/if}
  {/if}
  <div class="actions">
    {#if bound}
      <button class="primary" disabled={blocked}>
        {player ? 'Save changes' : 'Add player'}
      </button>
    {/if}
    {#if player || players.some(p => p.device === device)}
      <button type="button" class="quiet" disabled={saving} onclick={done}>Cancel</button>
    {/if}
  </div>
</form>

<style>
  form, .name { display: grid; gap: .75rem; min-width: 0; }
  .name { gap: .35rem; }
  input { min-width: 0; width: 100%; }
  fieldset { border: 0; margin: 0; padding: 0; min-width: 0; }
  legend { padding: 0; margin-bottom: .2rem; }
  legend span, .controls span { color: var(--muted); font-size: .88rem; }
  legend span { margin-left: .4rem; }
  .palette, .controls, .actions { display: flex; align-items: center; flex-wrap: wrap; }
  .controls, .actions { gap: .6rem 1rem; }
  .controls button { margin-left: auto; }
  .swatch { display: grid; place-items: center; width: clamp(32px, 10.1vw, 46px); height: 44px; cursor: pointer; color: black; }
  .swatch input, .swatch :global(svg) { grid-area: 1 / 1; }
  .swatch :global(svg) { pointer-events: none; }
  .swatch input { appearance: none; padding: 0; margin: 0; width: min(80%, 33px); height: auto; aspect-ratio: 1;
    border: 0; border-radius: 50%; background: var(--swatch); cursor: inherit; }
  .swatch input:checked { box-shadow: 0 0 0 2px var(--bg), 0 0 0 4px var(--fg); }
  .swatch input:focus-visible { outline-offset: 6px; }
  .swatch:has(:disabled) { opacity: .48; cursor: not-allowed; }
  kbd { display: inline-block; font: inherit; font-weight: 650; color: var(--fg); padding: .3rem .55rem;
    margin-left: .2rem; border-radius: .35rem; border-bottom: 3px solid var(--line); background: var(--raised); }
  p { color: var(--accent); margin: 0; font-size: .9rem; }
  p[role=alert] { color: var(--danger); }
  .hint { color: var(--muted); }
  .actions:empty { display: none; }
  @media (max-width: 520px) { .controls button { margin-left: 0; } }
  @media (max-height: 520px) and (min-width: 620px) {
    form { gap: .4rem; }
    .name { grid-template-columns: auto 1fr; align-items: center; }
  }
</style>
