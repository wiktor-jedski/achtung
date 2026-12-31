<script lang="ts">
  import { tick } from 'svelte';
  import { Pause, Play, X } from '@lucide/svelte';
  import Devices from '../lobby/Devices.svelte';
  import type { Request, Send } from '../client';
  import { Action, Phase, type RoomState } from '../wire/arena_pb';

  let { room, device, send, close }: {
    room: RoomState;
    device: number;
    send: Send;
    close: () => void;
  } = $props();
  const host = $derived(room.host === device);
  const players = $derived(room.players.filter(p => host || p.device === device));
  const connected = $derived(room.players.filter(p => room.devices.some(d => d.id === p.device && d.connected)).length);
  let devices = $state(false);
  let confirmation = $state<{ label: string; message: string; command: Request }>();
  let cancel = $state<HTMLButtonElement>();

  function modal(dialog: HTMLDialogElement) {
    dialog.showModal();
    return () => dialog.close();
  }

  async function ask(label: string, message: string, action: Action, player?: number) {
    confirmation = {label, message, command: {action, player}};
    await tick();
    cancel?.focus();
  }

  function run(command: Request) {
    close();
    send(command).catch(() => {});
  }
</script>

<dialog {@attach modal} oncancel={close} aria-label="Match menu">
  <header>
    <h2>Menu</h2>
    <button class="quiet icon" aria-label="Close menu" onclick={close}><X size={20}/></button>
  </header>
  {#if confirmation}
    <p role="alert">{confirmation.message}</p>
    <footer>
      <button bind:this={cancel} onclick={() => confirmation = undefined}>Cancel</button>
      <button class="danger" onclick={() => run(confirmation!.command)}>{confirmation.label}</button>
    </footer>
  {:else if devices}
    <Devices {room} {device} send={command => { close(); return send(command); }} close={() => devices = false} />
  {:else}
    <div class="actions">
      {#if room.paused}<strong>Paused{room.resumeSeconds ? `, resuming in ${room.resumeSeconds}` : ''}</strong>{/if}
      {#if host}
        {#if room.phase !== Phase.FINAL}
          {#if !room.paused}
            <button class="primary" onclick={() => run({action: Action.PAUSE})}><Pause size={18}/>Pause</button>
          {:else if !room.resumeSeconds}
            <button class="primary" onclick={() => run({action: Action.RESUME})}><Play size={18}/>Resume</button>
          {/if}
          <button disabled={connected < 2} onclick={() => ask('Restart round', 'Restart this round and keep all scores?', Action.RESTART)}>
            Restart round
          </button>
        {/if}
        <button onclick={() => ask('Reset match', 'Clear scores and return everyone to the lobby?', Action.RESET)}>Reset match</button>
        <button onclick={() => devices = true}>Manage devices</button>
      {/if}
      {#if players.length}
        <details>
          <summary>Remove player</summary>
          {#each players as player (player.id)}
            <button class="danger quiet" onclick={() => ask('Remove player', `Remove ${player.name} and their score?`, Action.REMOVE, player.id)}>
              Remove {player.name}
            </button>
          {/each}
        </details>
      {/if}
      <button onclick={() => ask('Leave room', 'Leave the room and give up all players on this device?', Action.LEAVE)}>Leave room</button>
      {#if host}
        <button class="danger" onclick={() => ask('Close room', 'Close the room for everyone?', Action.CLOSE)}>Close room</button>
      {/if}
    </div>
  {/if}
</dialog>

<style>
  dialog { width: min(92vw, 28rem); max-height: 90dvh; padding: 1.25rem; overflow-wrap: anywhere; }
  header, footer { display: flex; justify-content: space-between; align-items: center; gap: 1rem; }
  header { margin-bottom: 1rem; }
  h2 { font-size: 1.6rem; letter-spacing: -.04em; }
  footer { justify-content: end; }
  .actions { display: grid; gap: .55rem; text-align: center; }
  summary { cursor: pointer; min-height: 44px; padding: .65rem; font-weight: 650; }
  details button { width: 100%; }
</style>
