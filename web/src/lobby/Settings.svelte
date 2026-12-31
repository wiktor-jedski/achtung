<script lang="ts">
  import { untrack } from 'svelte';
  import { clone, create } from '@bufbuild/protobuf';
  import { ArrowLeft, RotateCcw } from '@lucide/svelte';
  import { Action, Effect, SettingsSchema, type Rule, type Settings } from '../wire/arena_pb';
  import type { Send } from '../client';
  import { effectNames } from '../palette';

  let { settings, rules, host, send, close }: {
    settings: Settings;
    rules: Rule[];
    host: boolean;
    send: Send;
    close: () => void;
  } = $props();

  const effects = effectNames.map((_, id) => id as Effect).filter(id => id !== Effect.NONE);
  const groups = $derived(effects.map(id => ({ id, rules: rules.filter(r => r.effect === id) })));
  const basic = $derived(rules.filter(r => !r.effect));
  let draft = $state(untrack(() => clone(SettingsSchema, settings)));
  let saving = $state(false);
  const current = $derived(host ? draft : settings);

  function reset() {
    draft = create(SettingsSchema, {
      values: Object.fromEntries(rules.map(rule => [rule.key, rule.initial])),
      pickups: true,
      enabled: effects,
    });
  }

  function toggle(id: Effect, enabled: boolean) {
    draft.enabled = enabled ? [...draft.enabled, id] : draft.enabled.filter(value => value !== id);
  }

  function apply(event: SubmitEvent) {
    event.preventDefault();
    if (!host || saving) return;
    saving = true;
    send({ action: Action.CONFIGURE, settings: draft }).then(close).catch(() => { saving = false; });
  }
</script>

{#snippet field(rule: Rule)}
  <label class="number">
    {rule.label}
    <input type="number" required min={rule.min} max={rule.max} step={rule.step}
      aria-label={rule.effect ? `${effectNames[rule.effect]} ${rule.label}` : rule.label}
      title={`${rule.min} to ${rule.max}, step ${rule.step}. Default: ${rule.initial}`}
      bind:value={current.values[rule.key]} />
  </label>
{/snippet}

<form onsubmit={apply}>
  <header>
    <button class="quiet" type="button" onclick={close}><ArrowLeft size={17} /> Back to room</button>
    <h2>Match settings</h2>
  </header>
  <p>{host ? 'Changing the settings clears player readiness.' : 'Only the host can change these settings.'}</p>
  <div class="layout">
    <fieldset disabled={!host || saving}>
      <legend>Match and arena</legend>
      <div class="values">
        {#each basic as rule (rule.key)}{@render field(rule)}{/each}
      </div>
      <p>Gap units are normal head diameters.</p>
    </fieldset>
    <fieldset disabled={!host || saving}>
      <legend>Pickups</legend>
      <label class="check">
        <input type="checkbox" checked={current.pickups} onchange={event => draft.pickups = event.currentTarget.checked} />
        Enable pickups
      </label>
      {#each groups as group (group.id)}
        <div class="effect">
          <label class="check">
            <input type="checkbox" checked={current.enabled.includes(group.id)}
              onchange={event => toggle(group.id, event.currentTarget.checked)} />
            {effectNames[group.id]}
          </label>
          {#each group.rules as rule (rule.key)}{@render field(rule)}{/each}
        </div>
      {/each}
    </fieldset>
  </div>
  {#if host}
    <footer>
      <button type="button" disabled={saving} onclick={reset}><RotateCcw size={16} /> Reset to defaults</button>
      <button class="primary" disabled={saving}>Apply settings</button>
    </footer>
  {/if}
</form>

<style>
  form { padding-bottom: 1rem; }
  header, footer { display: flex; align-items: center; flex-wrap: wrap; gap: .75rem; }
  h2 { margin: 0; letter-spacing: -.04em; font-size: 1.65rem; }
  p { color: var(--muted); font-size: .9rem; margin: .6rem 0 1.4rem; }
  .layout { display: grid; grid-template-columns: 1fr 1.1fr; gap: 2rem; }
  fieldset { border: 0; padding: 0; margin: 0; min-width: 0; }
  legend { padding: 0; margin-bottom: .8rem; font-size: 1.15rem; font-weight: 720; }
  .values { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: .8rem; align-items: end; }
  .number { display: grid; gap: .25rem; color: var(--muted); font-size: .85rem; min-width: 0; }
  .number input { min-width: 0; width: 100%; font-variant-numeric: tabular-nums; }
  input:disabled { opacity: 1; }
  .check { display: flex; align-items: center; gap: .5rem; min-height: 44px; cursor: pointer; }
  .check input { width: 20px; height: 20px; flex-shrink: 0; margin: 0; accent-color: var(--accent); }
  .effect { display: grid; grid-template-columns: 1.35fr 1fr 1fr; align-items: end;
    gap: .7rem; border-top: 1px solid var(--line); padding: .6rem 0; }
  .effect .number { font-size: .78rem; }
  footer { position: sticky; bottom: 0; justify-content: flex-end; background: var(--bg); border-top: 1px solid var(--line);
    padding: .75rem 0 max(.75rem, env(safe-area-inset-bottom)); gap: .5rem; }
  @media (max-width: 880px) {
    .layout { grid-template-columns: 1fr; gap: .5rem; }
    .effect { grid-template-columns: 1fr 1fr; gap: .2rem .65rem; }
    .effect .check { grid-column: 1 / -1; }
    footer button { padding-inline: .65rem; flex: auto; font-size: .88rem; }
  }
  @media (max-height: 480px) { footer { position: static; } }
</style>
