import { readFileSync } from 'node:fs';
import type { ServerResponse } from 'node:http';
import { gyral } from '@gyral/core/vite';
import { defineConfig, type Plugin } from 'vitest/config';

// Where fleet control is: FLEET_API_URL when set (the local stack's control
// port), else the api in public/config.json.
const api: string =
  process.env['FLEET_API_URL'] ??
  (JSON.parse(readFileSync(new URL('./public/config.json', import.meta.url), 'utf8')) as { api: string }).api;

/**
 * The console's Content-Security-Policy: its own scripts and styles, and calls
 * to fleet control only. A host serving the built console sends the same
 * header, with its own fleet control's origin (docs/FRONTEND.md).
 */
export const contentSecurityPolicy = (apiOrigin: string): string =>
  [
    "default-src 'self'",
    "script-src 'self'",
    "style-src 'self'",
    `connect-src 'self' ${apiOrigin}`,
    "img-src 'self' data:",
    "frame-ancestors 'none'",
    "base-uri 'self'",
    "form-action 'self'",
  ].join('; ');

/** Serves /config.json naming FLEET_API_URL, and the CSP, in dev and preview. */
function console(): Plugin {
  const serve = (url: string | undefined, res: ServerResponse): boolean => {
    res.setHeader('Content-Security-Policy', contentSecurityPolicy(new URL(api).origin));
    if (url === '/config.json' && process.env['FLEET_API_URL'] !== undefined) {
      res.setHeader('Content-Type', 'application/json');
      res.end(JSON.stringify({ api }));
      return true;
    }
    return false;
  };
  return {
    name: 'fleet-console',
    configureServer: (server) => {
      server.middlewares.use((req, res, next) => (serve(req.url, res) ? undefined : next()));
    },
    configurePreviewServer: (server) => {
      server.middlewares.use((req, res, next) => (serve(req.url, res) ? undefined : next()));
    },
  };
}

// The console is rendered in the browser only: no server renders it.
export default defineConfig({
  plugins: [gyral({ clientOnly: true }), console()],
  test: { environment: 'node', include: ['src/**/*.test.ts'] },
});
