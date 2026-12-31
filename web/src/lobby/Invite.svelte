<script lang="ts">
  import { Check, Copy } from '@lucide/svelte';
  import { renderSVG } from 'uqr';

  let { code }: { code: string } = $props();
  const link = $derived(`${location.origin}/r/${code}`);
  const qr = $derived(renderSVG(link, { border: 4, ecc: 'M' }));
  let copied = $state(false);
  let manual = $state(false);
  let field: HTMLInputElement;

  async function copy() {
    try {
      await navigator.clipboard.writeText(link);
      copied = true;
      manual = false;
    } catch {
      manual = true;
      field.focus();
      field.select();
    }
  }
</script>

<section aria-label="Invite to room">
  <img src={`data:image/svg+xml,${encodeURIComponent(qr)}`} alt={`QR code to join room ${code}`} />
  <div>
    <span>Room code</span>
    <strong>{code}</strong>
    <button onclick={copy}>{#if copied}<Check size={18} /> Copied{:else}<Copy size={18} /> Copy link{/if}</button>
  </div>
  <input readonly value={link} aria-label="Invite link" onfocus={() => field.select()} bind:this={field} />
  {#if manual}<span role="status">Copy the selected link to share it.</span>{/if}
</section>

<style>
  section { display: grid; align-items: center; gap: .8rem 1.15rem; grid-template-columns: minmax(100px, 40%) 1fr; }
  img { width: 100%; max-width: 168px; border-radius: 6px; }
  div { display: grid; justify-items: start; gap: .3rem; }
  span, input { color: var(--muted); font-size: .86rem; }
  strong { font-size: clamp(1.48rem, 2.4vw, 2rem); letter-spacing: .06em; user-select: all; }
  button { margin-top: .25rem; }
  input, span[role] { width: 100%; min-width: 0; grid-column: 1 / -1; }
  input { font-size: .88rem; text-overflow: ellipsis; }
</style>
