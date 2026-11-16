// Serves the built site as a host would: the prerendered pages and their
// assets, /config.json, /sitemap.xml and /robots.txt, the policy with every answer, and the 404 page with
// status 404 for any other address. PORT chooses the port (4173), and HOST
// the address it listens on: this machine alone (127.0.0.1) unless told, as
// the site's image tells it, to listen on every one (0.0.0.0).
import { readFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { fileURLToPath } from 'node:url';
import { toNodeListener } from '@gyral/ssr/node';
import { productionServer } from '@gyral/ssr/static';
import { siteConfig } from './config.ts';
import { createApp, robots, sitemap } from './site.ts';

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
const host = process.env['HOST'] ?? '127.0.0.1';
// What prerender wrote beside the pages, which the pages server does not serve.
const files: Readonly<Record<string, readonly [string, string]>> = {
  '/config.json': [JSON.stringify(config), 'application/json'],
  '/sitemap.xml': [sitemap(config), 'application/xml'],
  '/robots.txt': [robots(config), 'text/plain; charset=utf-8'],
};

createServer(
  toNodeListener((request: Request) => {
    const file = files[new URL(request.url).pathname];
    return file === undefined
      ? site.fetch(request)
      : new Response(file[0], { headers: { 'Content-Type': file[1], 'Content-Security-Policy': policy } });
  }),
).listen(port, host, () => {
  console.log(`the public site: http://${host}:${String(port)}`);
});
