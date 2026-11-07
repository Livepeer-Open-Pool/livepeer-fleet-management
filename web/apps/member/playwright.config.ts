// The member site's browser tests: the built site, served as a host would
// serve it (its Content-Security-Policy and /config.json naming two
// regions), against two regions of pools and fleet controls built from this
// checkout, on other origins, with a test wallet in the browser.
import { defineConfig, devices } from '@playwright/test';
import { HARNESS, MEMBER_ORIGIN, REGIONS, poolURL } from './e2e/stack.ts';

export default defineConfig({
  testDir: 'e2e',
  // One pair of regions for every test: they run in order.
  workers: 1,
  fullyParallel: false,
  forbidOnly: process.env['CI'] !== undefined,
  reporter: process.env['CI'] !== undefined ? 'list' : 'line',
  use: { baseURL: MEMBER_ORIGIN, trace: 'retain-on-failure', ...devices['Desktop Chrome'] },
  webServer: [
    {
      command: 'node e2e/regions.ts',
      url: `${HARNESS}/healthz`,
      timeout: 180_000,
      reuseExistingServer: false,
      // So the harness can stop the regions and remove their directory.
      gracefulShutdown: { signal: 'SIGTERM', timeout: 15_000 },
    },
    {
      command: `vite build && vite preview --host 127.0.0.1 --port ${new URL(MEMBER_ORIGIN).port} --strictPort`,
      url: MEMBER_ORIGIN,
      env: { POOL_REGIONS: JSON.stringify(REGIONS.map((r) => ({ id: r.id, name: r.name, api: poolURL(r.id) }))) },
      timeout: 120_000,
      reuseExistingServer: false,
    },
  ],
});
