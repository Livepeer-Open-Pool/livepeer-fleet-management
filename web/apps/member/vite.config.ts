import { readFileSync } from 'node:fs';
import type { ServerResponse } from 'node:http';
import { gyral } from '@gyral/core/vite';
import { defineConfig, type Plugin } from 'vitest/config';

interface ConfigRegion {
  readonly id: string;
  readonly name: string;
  readonly api: string;
}

// The regions: POOL_REGIONS when set (the browser tests' two), else those in
// public/config.json.
const configured = process.env['POOL_REGIONS'];
const regions: readonly ConfigRegion[] =
  configured !== undefined
    ? (JSON.parse(configured) as ConfigRegion[])
    : (JSON.parse(readFileSync(new URL('./public/config.json', import.meta.url), 'utf8')) as { regions: ConfigRegion[] }).regions;

/**
 * The site's Content-Security-Policy: its own scripts and styles, and calls
 * to the regions' pools only. A host serving the built site sends the same
 * header, with its own regions' origins (docs/FRONTEND.md).
 */
export const contentSecurityPolicy = (apiOrigins: readonly string[]): string =>
  [
    "default-src 'self'",
    "script-src 'self'",
    "style-src 'self'",
    `connect-src 'self' ${apiOrigins.join(' ')}`,
    "img-src 'self' data:",
    "frame-ancestors 'none'",
    "base-uri 'self'",
    "form-action 'self'",
  ].join('; ');

/** Serves /config.json naming POOL_REGIONS, and the policy, in dev and preview. */
function site(): Plugin {
  const serve = (url: string | undefined, res: ServerResponse): boolean => {
    res.setHeader('Content-Security-Policy', contentSecurityPolicy(regions.map((r) => new URL(r.api).origin)));
    if (url === '/config.json' && configured !== undefined) {
      res.setHeader('Content-Type', 'application/json');
      res.end(JSON.stringify({ regions }));
      return true;
    }
    return false;
  };
  return {
    name: 'pool-member',
    configureServer: (server) => {
      server.middlewares.use((req, res, next) => (serve(req.url, res) ? undefined : next()));
    },
    configurePreviewServer: (server) => {
      server.middlewares.use((req, res, next) => (serve(req.url, res) ? undefined : next()));
    },
  };
}

// The site is rendered in the browser only: no server renders it.
export default defineConfig({
  plugins: [gyral({ clientOnly: true }), site()],
  test: { environment: 'node', include: ['src/**/*.test.ts'] },
});
