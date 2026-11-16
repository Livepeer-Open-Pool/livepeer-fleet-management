// The site's config, at build and serve time. From the environment:
// SITE_CONFIG, the whole of it as JSON (the browser tests' regions and
// member site); or POOL_REGIONS, the regions as the admin and member sites
// take them, with MEMBER_SITE and SITE_ORIGIN (the site's image); else
// public/config.json, for development. The pages are rendered with it, and
// it is served at /config.json for the live parts.
import { readFileSync } from 'node:fs';
import { SiteConfig } from '../src/site-config.ts';

type Env = Readonly<Record<string, string | undefined>>;

/** Parses JSON a setting holds, naming the setting when it is not JSON. */
function json(setting: string, text: string): unknown {
  try {
    return JSON.parse(text) as unknown;
  } catch {
    throw new Error(`${setting} must be JSON; got "${text}"`);
  }
}

/** Parses the config, saying what is wrong under the name of the setting each part came from. */
function parse(config: unknown, setting: (path: readonly string[]) => string): SiteConfig {
  const parsed = SiteConfig.safeParse(config);
  if (parsed.success) return parsed.data;
  const problems = parsed.error.issues.map((issue) => `${setting(issue.path.map(String))}: ${issue.message}`);
  throw new Error(`the public site's config: ${problems.join('; ')}`);
}

const settings: Readonly<Record<string, string>> = { regions: 'POOL_REGIONS', member_site: 'MEMBER_SITE', origin: 'SITE_ORIGIN' };

export function siteConfig(env: Env = process.env): SiteConfig {
  const whole = env['SITE_CONFIG'];
  if (whole !== undefined) return parse(json('SITE_CONFIG', whole), (path) => ['SITE_CONFIG', ...path].join('.'));
  const regions = env['POOL_REGIONS'];
  if (regions !== undefined) {
    return parse(
      { regions: json('POOL_REGIONS', regions), member_site: env['MEMBER_SITE'], origin: env['SITE_ORIGIN'] },
      ([field, ...rest]) => [settings[field ?? ''] ?? field, ...rest].join('.'),
    );
  }
  return SiteConfig.parse(JSON.parse(readFileSync(new URL('../public/config.json', import.meta.url), 'utf8')));
}
