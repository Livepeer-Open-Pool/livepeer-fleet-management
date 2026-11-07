// The member journey in browsers: the built member and admin sites, each
// served as a host would serve it (its Content-Security-Policy and
// /config.json naming two regions), against two regions of pools and fleet
// controls built from this checkout and a dev chain in Docker.
import { defineConfig, devices } from '@playwright/test';
import { ADMIN_ORIGIN, HARNESS, MEMBER_ORIGIN, REGIONS, TX_URL, poolURL } from './e2e/stack.ts';

// US East names a block explorer, where both sites link its payments; EU West names none.
const regions = JSON.stringify(
  REGIONS.map((r) => ({ id: r.id, name: r.name, api: poolURL(r.id), ...(r.id === 'us-east' ? { tx_url: TX_URL } : {}) })),
);

/** A site of the workspace, built and served from its own directory. */
const site = (app: string, origin: string) => ({
  command: `pnpm exec vite build && pnpm exec vite preview --host 127.0.0.1 --port ${new URL(origin).port} --strictPort`,
  cwd: `../apps/${app}`,
  url: origin,
  env: { POOL_REGIONS: regions },
  timeout: 120_000,
  reuseExistingServer: false,
});

export default defineConfig({
  testDir: 'e2e',
  workers: 1,
  fullyParallel: false,
  forbidOnly: process.env['CI'] !== undefined,
  reporter: process.env['CI'] !== undefined ? 'list' : 'line',
  // A week closes and a payment is mined in the middle of it.
  timeout: 240_000,
  use: { trace: 'retain-on-failure', ...devices['Desktop Chrome'] },
  webServer: [
    {
      command: 'node e2e/regions.ts',
      url: `${HARNESS}/healthz`,
      timeout: 240_000,
      reuseExistingServer: false,
      // So the harness can stop the regions and the chain, and remove their directories.
      gracefulShutdown: { signal: 'SIGTERM', timeout: 20_000 },
    },
    site('member', MEMBER_ORIGIN),
    site('admin', ADMIN_ORIGIN),
  ],
});
