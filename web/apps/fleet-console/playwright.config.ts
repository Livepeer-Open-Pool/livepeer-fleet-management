// The console's browser tests: the built console, served as a host would
// serve it (its Content-Security-Policy and /config.json), against a real
// fleet control on another origin, so a test fails when CORS or the policy
// stops the console from reaching it.
import { defineConfig, devices } from '@playwright/test';
import { CONSOLE_ORIGIN, CONTROL_URL } from './e2e/stack.ts';

export default defineConfig({
  testDir: 'e2e',
  // One fleet control for every test: they run one at a time, each with its own ids.
  workers: 1,
  fullyParallel: false,
  forbidOnly: process.env['CI'] !== undefined,
  reporter: process.env['CI'] !== undefined ? 'list' : 'line',
  use: { baseURL: CONSOLE_ORIGIN, trace: 'retain-on-failure', ...devices['Desktop Chrome'] },
  webServer: [
    {
      command: 'node e2e/fleet-control.ts',
      url: `${CONTROL_URL}/healthz`,
      timeout: 120_000,
      reuseExistingServer: false,
      // So the launcher can stop fleet control and remove its directory.
      gracefulShutdown: { signal: 'SIGTERM', timeout: 10_000 },
    },
    {
      command: `vite build && vite preview --host 127.0.0.1 --port ${new URL(CONSOLE_ORIGIN).port} --strictPort`,
      url: CONSOLE_ORIGIN,
      env: { FLEET_API_URL: CONTROL_URL },
      timeout: 120_000,
      reuseExistingServer: false,
    },
  ],
});
