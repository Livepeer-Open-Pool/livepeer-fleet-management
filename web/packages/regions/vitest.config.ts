import { gyral } from '@gyral/core/vite';
import { defineConfig } from 'vitest/config';

// What the pool's sites share is rendered in the browser only; it is tested
// without a DOM.
export default defineConfig({
  plugins: [gyral({ clientOnly: true })],
  test: { environment: 'node', include: ['src/**/*.test.ts'] },
});
