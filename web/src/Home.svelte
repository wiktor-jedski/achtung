<script lang="ts">
  import { CircleHelp, X, Plus, Keyboard, Smartphone, Eye, Gamepad2, ChevronLeft, LogIn } from '@lucide/svelte';
  import { Mode } from './wire/arena_pb';
  import { hasWebGL } from './capabilities';
  import { targets } from './palette';

  let { mobile, invite, busy, join }: {
    mobile: boolean; invite: string; busy: boolean;
    join: (code: string, mode: Mode) => void;
  } = $props();
  let screen = $state<'home' | 'create' | 'join'>('home');
  let code = $state('');
  let mode = $state<Mode>(Mode.KEYBOARD);
  let missing = $state(false);
  let help: HTMLDialogElement;
  let input = $state<HTMLInputElement>();
  const roles = [
    { mode: Mode.KEYBOARD, name: 'Keyboard', icon: Keyboard, detail: 'Up to 8 players' },
    { mode: Mode.TOUCH, name: 'Touch', icon: Smartphone, detail: 'Play on this screen' },
    { mode: Mode.CONTROLLER, name: 'Controller', icon: Gamepad2, detail: 'Use another display' },
    { mode: Mode.SPECTATOR, name: 'Watch', icon: Eye, detail: 'Display only' },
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
    missing = false;
    if (screen === 'join' && !code) requestAnimationFrame(() => input?.focus());
    if (screen === 'home') history.replaceState(null, '', '/');
  }

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    if (mode !== Mode.CONTROLLER && !hasWebGL()) { missing = true; return; }
    join(screen === 'join' ? code : '', mode);
  }
</script>

<svelte:window onkeydown={e => { if (e.key === 'Escape' && !help.open && !busy) open('home'); }} />

<main>
  <img class="trails" src="/trails.svg" alt="" />
  <div class="front">
    {#if screen === 'home'}
      <section class="intro">
        <h1>Achtung,<br/>der Klon</h1>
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
            <input bind:this={input} autocomplete="off" autocapitalize="characters" spellcheck="false"
              placeholder="6 characters" pattern={'[A-HJ-NP-Z2-9]{6}'} title="Use six letters or digits without I, O, 0 or 1."
              required maxlength="6" value={code} oninput={e => {
                code = e.currentTarget.value.toUpperCase().replace(/\s/g, '');
                e.currentTarget.value = code;
              }} />
          </label>
        {/if}
        <fieldset>
          <legend>How will you join?</legend>
          <div class="roles">
            {#each roles as role (role.mode)}
              <label class={{ chosen: mode === role.mode }}>
                <input type="radio" name="mode" value={role.mode} bind:group={mode} onchange={() => missing = false} />
                <role.icon size={22} />
                <strong>{role.name}</strong>
                <small>{role.detail}</small>
              </label>
            {/each}
          </div>
        </fieldset>
        {#if missing}<p role="alert">WebGL 2 is unavailable. Use Controller to play on another display.</p>{/if}
        <button class="primary submit" disabled={busy}>{busy ? 'Connecting…' : screen === 'create' ? 'Create room' : 'Join room'}</button>
      </form>
    {/if}
    <footer>
      <button class="quiet" onclick={() => help.showModal()}><CircleHelp size={17}/>How to play</button>
      <a href="/licenses" target="_blank" rel="noreferrer">Licenses</a>
    </footer>
  </div>
</main>

<dialog bind:this={help}>
  <header><h2>How to play</h2><button class="icon quiet" aria-label="Close" onclick={() => help.close()}><X size={20}/></button></header>
  <p>Create a room. Send the link or share its six-character code. Play together on one keyboard, use a phone to steer or join on another screen.</p>
  <p>Press both controls to get ready. The host can start with two or more players.</p>
  <p>Hold left or right to turn. Your snake moves straight when you release both controls. Slip through gaps and avoid heads, trails and closed borders.</p>
  <p>Collect pickups for yourself <i style:background={targets[0]}></i>, your opponents <i style:background={targets[1]}></i> or everyone <i style:background={targets[2]}></i>.</p>
  <p>The last survivor earns one point. Reach the target with the required lead to win the match.</p>
</dialog>

<style>
  main { min-height: 100svh; position: relative; overflow: clip; isolation: isolate; }
  .front { position: relative; display: flex; flex-direction: column; justify-content: center; min-height: 100svh; width: 52%; padding: 5.5rem 0 5.5rem max(6vw, 2rem); }
  .trails { position: absolute; z-index: -1; height: max(115%, 65vw); width: auto; top: 50%; left: 52%; transform: translateY(-50%); }
  h1 { font-size: clamp(4.5rem, 10vw, 13rem); font-weight: 820; line-height: .94; letter-spacing: -.06em; margin: 0 0 .28em -.05em; }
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
  .roles { display: grid; grid-template-columns: repeat(2,1fr); gap: .6rem; }
  .roles label { display: grid; grid-template-columns: auto 1fr; gap: .4rem .65rem; align-items: center; padding: 1rem .85rem; background: var(--surface); border-radius: 12px; border: 1px solid var(--line); cursor: pointer; position: relative; }
  .roles label.chosen { background: #282414; border-color: var(--accent); color: var(--accent); }
  .roles label:focus-within { outline: 2px solid white; outline-offset: 2px; }
  .roles label:hover { border-color: var(--muted); }
  .roles input { position: absolute; opacity: 0; width: 1px; min-height: 1px; }
  .roles small { grid-column: 1/-1; color: var(--muted); font-size: .8rem; }
  form p { color: var(--danger); }
  footer { position: absolute; bottom: max(1.6rem, env(safe-area-inset-bottom)); display: flex; gap: 1.5rem; align-items: center; color: var(--muted); font-size: .9rem; }
  footer button { padding: 0; color: inherit; font-weight: 500; }
  footer a { text-decoration: none; color: inherit; }
  footer a:hover,footer button:hover { color: white; }
  dialog { max-width: min(460px,92vw); padding: 1.7rem; }
  dialog header { display: flex; justify-content: space-between; align-items: center; }
  dialog h2 { font-size: 2rem; }
  dialog p { color: #dadbe0; line-height: 1.55; }
  i { display: inline-block; width: .85em; height: .85em; border-radius: 50%; border: 1px solid white; vertical-align: middle; }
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
    .roles label { padding: .9rem .65rem; gap: .35rem; }
    .roles strong { font-size: .95rem; }
    .roles small { font-size: .75rem; }
    footer { left: 6vw; bottom: max(1rem, env(safe-area-inset-bottom)); }
  }
  @media (max-height: 550px) and (orientation: landscape) {
    .front, .front:has(.intro) { padding-block: 1.25rem 4.5rem; }
    .trails { top: 50%; left: 65%; width: auto; height: 115%; max-height: none; transform: translateY(-50%); }
    h1 { font-size: 18svh; }
    .actions { margin-top: 1rem; }
    footer { bottom: .5rem; }
  }
</style>
