import { gyral } from '@gyral/core/vite';
import { defineConfig } from 'vitest/config';

// The pages are rendered in the browser only, by the fleet console and the
// pool's admin site; their models are tested without a DOM.
export default defineConfig({
  plugins: [gyral({ clientOnly: true })],
  test: { environment: 'node', include: ['src/**/*.test.ts'] },
});
