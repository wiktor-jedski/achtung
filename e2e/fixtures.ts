import { test as base, expect } from '@playwright/test';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { createInterface } from 'node:readline';

export const test = base.extend<{ origin: string }>({
  origin: async ({}, use) => {
    const server = spawn('./bin/achtung', [], {
      env: {
        ...process.env,
        ACHTUNG_ADDR: '127.0.0.1:0', ACHTUNG_OPS_ADDR: '127.0.0.1:0',
        ACHTUNG_SEED: '367', ACHTUNG_TRUST_PROXY: 'false', ACHTUNG_ORIGIN: '',
      },
      stdio: ['ignore', 'pipe', 'inherit'],
    });
    const done = once(server, 'exit');
    try {
      const lines = createInterface({ input: server.stdout });
      const [line] = await once(lines, 'line');
      const { address } = JSON.parse(line);
      if (!address) throw new Error(line);
      await use(`http://${address}`);
    } finally {
      server.kill('SIGTERM');
      const [status] = await done;
      expect(status).toBe(0);
    }
  },
});
export { expect };
