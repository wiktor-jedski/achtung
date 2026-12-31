<script lang="ts">
  import { ArrowLeft, Crown, WifiOff } from '@lucide/svelte';
  import { Action, Mode, type RoomState } from '../wire/arena_pb';
  import type { Send } from '../client';
  import { modeLabel } from './helpers';

  let { room, device, send, close }: {
    room: RoomState;
    device: number;
    send: Send;
    close: () => void;
  } = $props();
  const spectators = $derived(room.devices.filter(d => d.mode === Mode.SPECTATOR).length);
</script>

<header>
  <button class="quiet" onclick={close}><ArrowLeft size={17} /> Back to room</button>
  <h2>Devices</h2>
  <span>{spectators} of 8 spectators</span>
</header>
<ul>
  {#each room.devices as participant (participant.id)}
    {const names = $derived(room.players.filter(p => p.device === participant.id).map(p => p.name))}
    <li>
      <div>
        <strong>{modeLabel(participant.mode)} {participant.id}</strong>
        {#if participant.id === device}<span>This device</span>{/if}
        {#if participant.id === room.host}<span class="host"><Crown size={15} /> Host</span>{/if}
        {#if !participant.connected}<span><WifiOff size={16} /> Disconnected</span>{/if}
        {#if names.length}<small>{names.join(', ')}</small>{/if}
      </div>
      {#if room.host === device && participant.id !== device}
        <div>
          {#if participant.connected}
            <button onclick={() => send({ action: Action.TRANSFER, device: participant.id }).catch(() => {})}>Make host</button>
          {/if}
          <button class="danger quiet" onclick={() => send({ action: Action.REMOVE, device: participant.id }).catch(() => {})}>Kick device</button>
        </div>
      {/if}
    </li>
  {/each}
</ul>

<style>
  header, li, div, span { display: flex; flex-wrap: wrap; align-items: center; gap: .6rem; }
  h2 { margin: 0; letter-spacing: -.04em; font-size: 1.65rem; }
  span, small { color: var(--muted); font-size: .88rem; gap: .35rem; }
  .host { color: var(--accent); }
  small { flex: 1 0 100%; overflow-wrap: anywhere; }
  ul { list-style: none; padding: 0; }
  li { border-top: 1px solid var(--line); padding-block: .9rem; justify-content: space-between; }
</style>
