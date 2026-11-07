// The site's config, at build and serve time: SITE_CONFIG when set (the
// browser tests' regions and member site), else public/config.json. The
// pages are rendered with it, and it is served at /config.json for the live
// parts.
import { readFileSync } from 'node:fs';
import { SiteConfig } from '../src/site-config.ts';

export function siteConfig(): SiteConfig {
  const text = process.env['SITE_CONFIG'] ?? readFileSync(new URL('../public/config.json', import.meta.url), 'utf8');
  return SiteConfig.parse(JSON.parse(text));
}
