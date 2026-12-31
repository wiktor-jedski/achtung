import { createServer } from 'vite';
import { spawn } from 'node:child_process';
import { watch } from 'node:fs';
import { once } from 'node:events';

const vite = await createServer();
const env = { ...process.env, ACHTUNG_ADDR: '127.0.0.1:8080', ACHTUNG_OPS_ADDR: '127.0.0.1:9090' };
let backend;
let changed = true;
let building = false;
let closing = false;
let timer;

async function start() {
  if (building) return;
  building = true;
  while (changed && !closing) {
    changed = false;
    const build = spawn('go', ['build', '-o', 'bin/dev', '.'], { stdio: 'inherit' });
    const [exit] = await once(build, 'exit');
    if (exit || closing) continue;
    if (backend?.exitCode === null && !backend.killed) {
      backend.kill();
      await once(backend, 'exit');
    }
    if (!closing) backend = spawn('bin/dev', [], { env, stdio: 'inherit' });
  }
  building = false;
}

let schemaChanged = false;
function changedFile(name) {
  if (!name || !/^(main\.go|go\.(mod|sum)|internal\/.*\.go|proto\/.*\.proto)$/.test(name)) return;
  schemaChanged ||= name.endsWith('.proto');
  clearTimeout(timer);
  timer = setTimeout(async () => {
    if (schemaChanged) {
      schemaChanged = false;
      const generate = spawn('npm', ['run', 'generate'], { stdio: 'inherit' });
      if ((await once(generate, 'exit'))[0]) return;
    }
    changed = true;
    await start();
  }, 125);
}
const watchers = ['.', 'internal', 'proto'].map(dir =>
  watch(dir, { recursive: dir !== '.' }, (_, name) => changedFile(dir === '.' ? name : `${dir}/${name}`))
);

async function close() {
  closing = true;
  for (const watcher of watchers) watcher.close();
  clearTimeout(timer);
  backend?.kill();
  await vite.close();
}
process.once('SIGINT', close);
process.once('SIGTERM', close);
await start();
if (!closing) {
  await vite.listen();
  vite.printUrls();
}
