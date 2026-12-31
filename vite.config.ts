import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { gzipSync } from 'node:zlib';

const notices = [
  ['Lucide and Feather', 'node_modules/@lucide/svelte/LICENSE'],
  ['Inter', 'node_modules/@fontsource-variable/inter/LICENSE'],
  ['Svelte', 'node_modules/svelte/LICENSE.md'],
  ['uqr', 'node_modules/uqr/LICENSE'],
  ['Protobuf-ES', 'licenses/protobuf-es.txt'],
].map(([name, path]) => `${name}\n\n${readFileSync(path, 'utf8')}`).join('\n\n');

export default defineConfig({
  root: 'web',
  plugins: [svelte(), {
    name: 'embedded-files',
    configureServer(server) {
      server.middlewares.use('/licenses', (_req, res) => {
        res.setHeader('Content-Type', 'text/plain; charset=utf-8');
        res.end(notices);
      });
    },
    generateBundle() {
      this.emitFile({ type: 'asset', fileName: 'licenses.txt', source: notices });
    },
    // Vite resolves dynamic imports and CSS markers after generateBundle.
    writeBundle({ dir }) {
      if (!dir) throw new Error('Expected a client output directory.');
      for (const file of readdirSync(dir, { recursive: true, encoding: 'utf8' })) {
        if (!/\.(js|css|html|svg|txt)$/.test(file)) continue;
        const path = join(dir, file);
        writeFileSync(`${path}.gz`, gzipSync(readFileSync(path), { level: 9 }));
      }
    },
  }],
  server: {
    host: true,
    proxy: { '/ws': { target: 'ws://127.0.0.1:8080', ws: true } },
  },
  build: {
    outDir: '../dist',
    emptyOutDir: true,
    target: 'es2024',
  },
});
