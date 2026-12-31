import { defineConfig } from '@playwright/test';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  timeout: 35_000,
  workers: 3,
  reporter: 'list',
  outputDir: join(tmpdir(), `achtung-playwright-${process.pid}`),
  use: {
    browserName: 'chromium',
    viewport: { width: 1440, height: 900 },
    launchOptions: { args: ['--enable-unsafe-swiftshader'] },
  },
});
