import { defineConfig } from 'vitest/config';

// The reporter takes what it listens on and what it sends with, so it is
// tested without a browser.
export default defineConfig({
  test: { environment: 'node', include: ['src/**/*.test.ts'] },
});
