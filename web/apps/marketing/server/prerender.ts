// After `vite build`: renders every page to dist/static, and the 404 page to
// dist/static/404.html, with config.json, sitemap.xml and robots.txt beside
// them, for any host to serve as files. A host sends the
// policy dist/content-security-policy.txt holds with every page.
import { writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { contentSecurityPolicy } from '@gyral/ssr';
import { componentsFromManifest, prerender } from '@gyral/ssr/static';
import { siteConfig } from './config.ts';
import { createApp, csp, robots, sitemap, staticPaths, styles } from './site.ts';

const dist = fileURLToPath(new URL('../dist', import.meta.url));
const config = siteConfig();
const app = createApp({ config, components: await componentsFromManifest(join(dist, 'client')) });
const pages = await prerender({ app, paths: staticPaths, outDir: join(dist, 'static') });
const missing = await app.fetch(new Request('http://localhost/404/')).text();
writeFileSync(join(dist, 'static', '404.html'), missing);
writeFileSync(join(dist, 'static', 'config.json'), JSON.stringify(config));
writeFileSync(join(dist, 'static', 'sitemap.xml'), sitemap(config));
writeFileSync(join(dist, 'static', 'robots.txt'), robots(config));
writeFileSync(join(dist, 'content-security-policy.txt'), await contentSecurityPolicy({ styles, ...csp(config) }));
console.log(`prerendered ${pages.map((p) => p.path).join(', ')}, and 404.html`);
