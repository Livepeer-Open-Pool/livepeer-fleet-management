// Serves the built site as a host would: the prerendered pages and their
// assets, /config.json, the policy with every answer, and the 404 page with
// status 404 for any other address. PORT chooses the port (4173).
import { readFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { fileURLToPath } from 'node:url';
import { toNodeListener } from '@gyral/ssr/node';
import { productionServer } from '@gyral/ssr/static';
import { siteConfig } from './config.ts';
import { createApp } from './site.ts';

const dist = fileURLToPath(new URL('../dist', import.meta.url));
const config = siteConfig();
const policy = readFileSync(new URL('../dist/content-security-policy.txt', import.meta.url), 'utf8');
const site = await productionServer({
  distDir: dist,
  createApp: ({ components }) => createApp({ config, components }),
  onResponse: (response) => {
    const headers = new Headers(response.headers);
    headers.set('Content-Security-Policy', policy);
    return new Response(response.body, { status: response.status, statusText: response.statusText, headers });
  },
});

const port = Number(process.env['PORT'] ?? 4173);
createServer(
  toNodeListener((request: Request) =>
    new URL(request.url).pathname === '/config.json'
      ? new Response(JSON.stringify(config), { headers: { 'Content-Type': 'application/json', 'Content-Security-Policy': policy } })
      : site.fetch(request),
  ),
).listen(port, '127.0.0.1', () => {
  console.log(`the public site: http://127.0.0.1:${String(port)}`);
});
