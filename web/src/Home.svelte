<script lang="ts">
  import { ChevronLeft, Eye, Keyboard, LogIn, Plus, Smartphone } from '@lucide/svelte';
  import { Mode } from './wire/arena_pb';
  import HowToPlay from './HowToPlay.svelte';

  let { mobile, invite, busy, join }: {
    mobile: boolean; invite: string; busy: boolean;
    join: (code: string, mode: Mode) => void;
  } = $props();
  let screen = $state<'home' | 'create' | 'join'>('home');
  let code = $state('');
  let mode = $state<Mode>(Mode.KEYBOARD);
  let input = $state<HTMLInputElement>();
  const roles = [
    { mode: Mode.KEYBOARD, name: 'Keyboard', icon: Keyboard },
    { mode: Mode.TOUCH, name: 'Touch', icon: Smartphone },
    { mode: Mode.SPECTATOR, name: 'Watch', icon: Eye },
  ];
  let initialized = false;
  $effect(() => {
    if (!initialized && invite) {
      code = invite;
      open('join');
      initialized = true;
    }
  });

  function open(next: typeof screen) {
    screen = next;
    mode = mobile ? Mode.TOUCH : Mode.KEYBOARD;
    if (screen === 'join' && !code) requestAnimationFrame(() => input?.focus());
    if (screen === 'home') history.replaceState(null, '', '/');
  }

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    join(screen === 'join' ? code : '', mode);
  }
</script>

<svelte:window onkeydown={e => {
  if (e.key === 'Escape' && !busy && !(e.target instanceof Element && e.target.closest('dialog'))) open('home');
}} />

<main>
  <img class="trails" src="/trails.svg" alt="" />
  <div class="front">
    {#if screen === 'home'}
      <section class="intro">
        <h1>Achtung, <span>der Klon!</span></h1>
        <p>Dodge the trails. Be the last snake moving.</p>
        <div class="actions">
          <button class="primary" onclick={() => open('create')}><Plus size={21} strokeWidth={2.5}/>Create room</button>
          <button onclick={() => open('join')}><LogIn size={20}/>Join room</button>
        </div>
      </section>
    {:else}
      <form onsubmit={submit}>
        <button type="button" class="quiet back" onclick={() => open('home')} disabled={busy}><ChevronLeft size={18}/>Back</button>
        <h2>{screen === 'create' ? 'Create room' : 'Join room'}</h2>
        {#if screen === 'join'}
          <label class="code">Room code
            <input bind:this={input} autocomplete="off" autocapitalize="off" autocorrect="off" spellcheck="false"
              placeholder="6 characters" pattern={'[a-hj-np-z2-9]{6}'} title="Use six letters or digits without I, O, 0 or 1."
              required maxlength="6" value={code} oninput={e => {
                code = e.currentTarget.value.toLowerCase().replace(/\s/g, '');
                e.currentTarget.value = code;
              }} />
          </label>
        {/if}
        <fieldset>
          <legend>How will you join?</legend>
          <div class="roles">
            {#each roles as role (role.mode)}
              <label class={{ chosen: mode === role.mode }}>
                <input type="radio" name="mode" value={role.mode} bind:group={mode} />
                <role.icon size={20} />
                <strong>{role.name}</strong>
              </label>
            {/each}
          </div>
        </fieldset>
        <button class="primary submit" disabled={busy}>{busy ? 'Connecting…' : screen === 'create' ? 'Create room' : 'Join room'}</button>
      </form>
    {/if}
    <footer>
      <HowToPlay />
      <a href="/licenses" target="_blank" rel="noreferrer">Licenses</a>
    </footer>
  </div>
</main>

<style>
  main { min-height: 100svh; position: relative; overflow: clip; isolation: isolate; }
  .front { position: relative; display: flex; flex-direction: column; justify-content: center; min-height: 100svh; width: 52%; padding: 5.5rem 0 5.5rem max(6vw, 2rem); }
  .trails { position: absolute; z-index: -1; height: max(115%, 65vw); width: auto; top: 50%; left: 52%; transform: translateY(-50%); }
  h1 { font-size: clamp(4.5rem, 10vw, 13rem); font-weight: 820; line-height: .94; letter-spacing: -.06em; margin: 0 0 .28em -.05em; }
  h1 span { display: block; }
  .intro p { color: #d3d4dc; font-size: clamp(1rem, 1.48vw, 1.45rem); letter-spacing: -.02em; text-wrap: balance; }
  .actions { display: flex; gap: .75rem; margin-top: 2rem; flex-wrap: wrap; }
  .actions button,.submit { min-height: 3.5rem; padding: 0 1.5rem; font-size: 1.05rem; }
  .actions button:not(.primary) { background: transparent; border-color: #666873; }
  .actions button:not(.primary):hover { background: var(--raised); }
  form { width: min(100%, 430px); display: grid; gap: 1.4rem; }
  h2 { font-size: clamp(2.4rem,4vw,4rem); margin: 0; line-height: 1; letter-spacing: -.06em; }
  .back { justify-self: start; padding: 0; color: var(--muted); }
  .code,legend { font-size: .95rem; font-weight: 600; }
  .code { display: grid; gap: .6rem; }
  .code input { font: inherit; letter-spacing: .22em; padding: .8rem 1rem; font-size: 1.4rem; }
  .code input::placeholder { font-size: 1rem; letter-spacing: normal; }
  fieldset { margin: 0; padding: 0; border: 0; min-width: 0; }
  legend { padding: 0; margin-bottom: .6rem; }
  .roles { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: .6rem; }
  .roles label { display: grid; justify-items: center; align-content: center; gap: .35rem; padding: .85rem .35rem; background: var(--surface); border-radius: 12px; border: 1px solid var(--line); cursor: pointer; position: relative; text-align: center; }
  .roles label.chosen { background: #282414; border-color: var(--accent); color: var(--accent); }
  .roles label:focus-within { outline: 2px solid white; outline-offset: 2px; }
  .roles label:hover { border-color: var(--muted); }
  .roles input { position: absolute; opacity: 0; width: 1px; min-height: 1px; }
  .roles strong { font-size: .92rem; letter-spacing: -.01em; }
  footer { position: absolute; bottom: max(1.6rem, env(safe-area-inset-bottom)); display: flex; gap: 1.5rem; align-items: center; color: var(--muted); font-size: .9rem; }
  footer a { text-decoration: none; color: inherit; }
  footer a:hover { color: white; }
  @media (max-width: 820px) {
    .front { width: 60%; padding-left: 5vw; }
    .trails { left: 65%; }
    .actions button { padding-inline: 1rem; }
  }
  @media (max-width: 640px), (max-aspect-ratio: 4/5) {
    main { display: flex; flex-direction: column; }
    .front { padding: 2rem 6vw 6rem; width: 100%; min-height: 100svh; align-items: center; }
    .front:has(.intro) { padding-top: max(33svh, 10rem); }
    .trails { top: 0; transform: translateY(-55%) rotate(9deg); width: 115%; max-height: 64svh; height: auto; left: -4%; }
    main:has(form) .trails { display: none; }
    .intro { width: 100%; max-width: 450px; }
    h1 { font-size: min(19vw, 12svh, 6.7rem); }
    .actions { gap: .6rem; }
    .actions button { flex: 1; font-size: .95rem; padding-inline: .5rem; }
    .roles { gap: .5rem; }
    .roles label { padding: .8rem .3rem; }
    .roles strong { font-size: .88rem; }
    footer { left: 6vw; bottom: max(1rem, env(safe-area-inset-bottom)); }
  }
  @media (max-height: 550px) and (orientation: landscape) {
    .front, .front:has(.intro) { padding-block: 1.25rem 4.5rem; }
    .trails { top: 50%; left: 65%; width: auto; height: 115%; max-height: none; transform: translateY(-50%); }
    h1 { font-size: min(18svh, 10vw); }
    .actions { margin-top: 1rem; }
    footer { bottom: .5rem; }
  }
</style>
