// The public site's pages, rendered on the server: at build time
// (server/prerender.ts) and per request by its server (server/serve.ts).
// Every page is plain HTML that works without scripts; its live parts are
// components that read the regions once scripts run, and say before then
// what they will show.
import { readFileSync } from 'node:fs';
import { html, nothing, type TemplateResult } from '@gyral/core';
import { renderPage, type ComponentAssets, type CspOptions } from '@gyral/ssr';
import type { SiteConfig } from '../src/site-config.ts';
import '../src/region-status.ts';
import '../src/pool-facts.ts';
import '../src/pool-deployments.ts';
import '../src/pool-leaderboard.ts';
import '../src/pool-terms.ts';
import { connect, deployments, home, howItWorks, join, leaderboard, notFound, terms } from './pages.ts';

export interface AppOptions {
  readonly config: SiteConfig;
  /** The components' client modules, from the build; undefined renders without loading any (tests). */
  readonly components: ComponentAssets | undefined;
}

/** The site's stylesheet, inlined in every page and allowed by its hash. */
export const styles = readFileSync(new URL('../src/site.css', import.meta.url), 'utf8');

/** The site's policy: its own scripts, and calls to the regions' pools only. */
export const csp = (config: SiteConfig): CspOptions => ({
  directives: {
    'default-src': "'self'",
    'script-src': "'self'",
    'connect-src': ["'self'", ...config.regions.map((r) => new URL(r.api).origin)].join(' '),
    'img-src': "'self' data:",
    'frame-ancestors': "'none'",
    'base-uri': "'self'",
    'form-action': "'self'",
  },
});

export interface Page {
  readonly title: string;
  readonly nav: string; // the navigation's label for it
  readonly description: string;
  readonly body: (config: SiteConfig) => TemplateResult;
}

/** Every page, by its address; each is prerendered. */
export const pages: Readonly<Record<string, Page>> = {
  '/': home,
  '/how-it-works/': howItWorks,
  '/deployments/': deployments,
  '/leaderboard/': leaderboard,
  '/connect/': connect,
  '/terms/': terms,
  '/join/': join,
};

export const staticPaths: readonly string[] = Object.keys(pages);

/** A page's canonical address: the site's origin and its path. */
const canonical = (config: SiteConfig, path: string): string => new URL(path, config.origin).href;

/** The pool, as structured data for search engines, on the home page. */
const organization = (config: SiteConfig) => ({
  '@context': 'https://schema.org',
  '@type': 'Organization',
  name: 'Open Pool',
  url: canonical(config, '/'),
  description: home.description,
});

/** Every page, by its canonical address, for search engines. */
export function sitemap(config: SiteConfig): string {
  const urls = staticPaths.map((p) => `  <url><loc>${canonical(config, p)}</loc></url>`);
  return ['<?xml version="1.0" encoding="UTF-8"?>', '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">', ...urls, '</urlset>', ''].join('\n');
}

/** Every crawler may read every page; the sitemap lists them. */
export const robots = (config: SiteConfig): string => `User-agent: *\nAllow: /\n\nSitemap: ${canonical(config, '/sitemap.xml')}\n`;

function frame(path: string | undefined, body: TemplateResult): TemplateResult {
  return html`
    <header class="site-header">
      <a href="/" class="site-name">Open Pool</a>
      <nav aria-label="Pages">
        ${Object.entries(pages)
          .filter(([p]) => p !== '/')
          .map(([p, page]) => html`<a href=${p} aria-current=${p === path ? 'page' : nothing}>${page.nav}</a>`)}
      </nav>
    </header>
    <main>${body}</main>
    <footer class="site-footer">
      <region-status></region-status>
      <p class="muted">Open Pool is a pool of GPU servers on <a href="https://livepeer.org">Livepeer</a>.</p>
    </footer>
  `;
}

/** The site as a fetch handler: each page at its address, and a 404 page for the rest. */
export function createApp(options: AppOptions): { fetch: (request: Request) => Response } {
  const shared = { lang: 'en', styles, csp: csp(options.config), ...(options.components === undefined ? {} : { components: options.components }) };
  return {
    fetch: (request) => {
      const path = new URL(request.url).pathname;
      const page = pages[path];
      if (page === undefined) {
        return renderPage(
          { ...shared, title: `${notFound.title} · Open Pool`, description: notFound.description, robots: 'noindex', body: frame(undefined, notFound.body(options.config)) },
          { status: 404 },
        );
      }
      return renderPage({
        ...shared,
        title: path === '/' ? page.title : `${page.title} · Open Pool`,
        description: page.description,
        canonical: canonical(options.config, path),
        ...(path === '/' ? { jsonLd: [organization(options.config)] } : {}),
        body: frame(path, page.body(options.config)),
      });
    },
  };
}
