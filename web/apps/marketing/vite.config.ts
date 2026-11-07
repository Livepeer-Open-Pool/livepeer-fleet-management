import { gyral } from '@gyral/core/vite';
import { defineConfig } from 'vitest/config';

// The client build only: server/site.ts renders every page, and
// server/prerender.ts writes them to dist/static. `components: true` gives
// each component its own client module, so a page loads only the live parts
// it rendered, and a page with none loads no JavaScript.
export default defineConfig({
  plugins: [gyral({ components: true })],
  build: { outDir: 'dist/client', emptyOutDir: true },
  test: { environment: 'node', include: ['src/**/*.test.ts', 'server/**/*.test.ts'] },
});
