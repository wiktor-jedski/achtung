<script lang="ts">
  import { onMount } from 'svelte';
  import { AlertTriangle, X } from '@lucide/svelte';
  import Home from './Home.svelte';
  import Lobby from './lobby/Lobby.svelte';
  import Play from './play/Play.svelte';
  import { Arena } from './arena/arena';
  import { Client } from './client';
  import { mobile } from './capabilities';
  import { Action, Phase, Mode, type RoomState, type Rule } from './wire/arena_pb';

  const code = /^\/r\/([^/]+)\/?$/.exec(location.pathname)?.[1]?.toLowerCase() ?? '';
  const arena = new Arena();
  const held = new Set<string>();
  let room = $state.raw<RoomState>();
  let rules = $state.raw<Rule[]>([]);
  let device = $state(0);
  let status = $state<'joining' | 'online' | 'recovering' | 'offline'>('offline');
  let error = $state('');
  let reload = $state(false);
  let menu = $state(false);
  let invite = $state(code);
  let errorTimer: number;
  const local = $derived(room?.players.filter(p => p.device === device) ?? []);
  const mode = $derived(room?.devices.find(d => d.id === device)?.mode);
  const setup = $derived(room && (room.phase === Phase.LOBBY ||
    (room.phase !== Phase.FINAL && !local.some(p => !p.pending))));

  function showError(reason: string) {
    clearTimeout(errorTimer);
    error = reason;
    if (!reload) errorTimer = window.setTimeout(() => error = '', 6500);
  }

  const client = new Client({
    status(value) {
      status = value;
      if (value !== 'online') held.clear();
      if (value === 'joining' || value === 'online') { error = ''; reload = false; }
    },
    event(message) {
      if (message.welcome) {
        device = message.welcome.device;
        rules = message.welcome.rules;
      }
      if (message.room) {
        const next = message.room;
        if (next.paused && !room?.paused || next.phase === Phase.LOBBY && room?.phase !== Phase.LOBBY) held.clear();
        room = next;
        arena.update(next, device);
        invite = '';
      }
      if (message.frame) arena.frame(message.frame);
    },
    input: (player, left, right, seq) => arena.input(player, left, right, seq),
    error: showError,
    exit(reason) {
      room = undefined;
      device = 0;
      menu = false;
      arena.clear();
      reload = /reload|restarting/i.test(reason);
      showError(reason);
    },
  });

  function key(event: KeyboardEvent, down: boolean) {
    if (mode !== Mode.KEYBOARD || event.repeat || !room || setup) return;
    if (down && (menu || event.target instanceof HTMLInputElement ||
        event.target instanceof HTMLSelectElement || event.target instanceof HTMLTextAreaElement ||
        room.paused && !room.resumeSeconds)) return;
    const player = local.find(p => event.code === p.leftKey || event.code === p.rightKey);
    if (!player || held.has(event.code) === down) return;
    event.preventDefault();
    if (down) held.add(event.code);
    else held.delete(event.code);
    client.steer(player.id, held.has(player.leftKey), held.has(player.rightKey));
  }

  function release() {
    for (const p of local) {
      if (held.has(p.leftKey) || held.has(p.rightKey)) client.steer(p.id, false, false);
    }
    held.clear();
  }

  $effect(() => { if (menu || setup) release(); });

  onMount(() => {
    if (code) client.recover(code);
    return () => {
      client.stop();
      arena.clear();
      clearTimeout(errorTimer);
    };
  });
</script>

<svelte:window onkeydown={e => key(e, true)} onkeyup={e => key(e, false)} onblur={release} />
<svelte:document onvisibilitychange={() => { if (document.hidden) release(); }} />

{#if room && setup}
  <Lobby {room} {device} {rules} send={client.send} />
{:else if room}
  <Play {room} {device} {arena} send={client.send} steer={client.steer} bind:menu />
{:else}
  <Home {invite} busy={status !== 'offline'} join={code => client.join(code, mobile ? Mode.TOUCH : Mode.KEYBOARD)} />
{/if}

{#if status === 'recovering'}
  <aside class="reconnecting" role="status">Reconnecting…</aside>
{:else if error}
  <aside class="notice" role="alert">
    <AlertTriangle size={18}/><span>{error}</span>
    {#if reload}<button onclick={() => location.reload()}>Reload</button>{/if}
    <button class="quiet icon" aria-label="Dismiss" onclick={() => error = ''}><X size={18}/></button>
  </aside>
{:else if room?.idleSeconds}
  <aside class="notice" role="status">Room closes in {room.idleSeconds} s without activity.</aside>
{/if}

<style>
  aside { position: fixed; z-index: 100; display: flex; align-items: center; gap: .75rem; background: var(--raised); border: 1px solid var(--line); padding: .6rem 1rem; border-radius: 12px; top: max(1rem,env(safe-area-inset-top)); left: 50%; transform: translateX(-50%); width: max-content; max-width: 94vw; box-shadow: 0 6px 24px #0007; }
  .reconnecting { top: 50%; transform: translate(-50%,-50%); padding: 1.25rem 2rem; }
  aside :global(svg) { flex-shrink: 0; }
</style>
