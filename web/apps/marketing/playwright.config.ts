// The public site's browser tests: the built and prerendered site, served
// as a host would serve it (its Content-Security-Policy, /config.json and a
// 404 page), against two regions of pools and fleet controls built from this
// checkout, on other origins.
import { defineConfig, devices } from '@playwright/test';
import { HARNESS, SITE_ORIGIN, siteConfig } from './e2e/stack.ts';

export default defineConfig({
  testDir: 'e2e',
  // One pair of regions for every test: they run in order.
  workers: 1,
  fullyParallel: false,
  forbidOnly: process.env['CI'] !== undefined,
  reporter: process.env['CI'] !== undefined ? 'list' : 'line',
  use: { baseURL: SITE_ORIGIN, trace: 'retain-on-failure', ...devices['Desktop Chrome'] },
  webServer: [
    {
      command: 'node e2e/regions.ts',
      url: `${HARNESS}/healthz`,
      timeout: 180_000,
      reuseExistingServer: false,
      gracefulShutdown: { signal: 'SIGTERM', timeout: 15_000 },
    },
    {
      command: 'vite build && node server/prerender.ts && node server/serve.ts',
      url: SITE_ORIGIN,
      env: { SITE_CONFIG: siteConfig, PORT: new URL(SITE_ORIGIN).port },
      timeout: 120_000,
      reuseExistingServer: false,
    },
  ],
});
