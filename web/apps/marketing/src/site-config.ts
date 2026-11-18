// The public site's config: the pool's regions, in the order the site asks
// them, the member site people apply on, and the site's own origin. The build renders the pages
// with it, and the live parts read it again from /config.json at the site's
// root (docs/FRONTEND.md, rule 5).
import './errors.ts';
import type { Command } from '@gyral/core';
import { get } from '@gyral/http';
import { Region } from '@lfm/regions';
import { z } from 'zod';

export const SiteConfig = z.object({
  regions: z.array(Region).min(1),
  member_site: z.url(),
  /** The site's own public origin, which canonical links and the sitemap name. */
  origin: z.url(),
});
export type SiteConfig = z.infer<typeof SiteConfig>;

/** Reads /config.json for a live part. */
export const loadConfig = <M>(loaded: (regions: readonly Region[]) => M, failed: () => M): Command<M> =>
  get('/config.json', { schema: SiteConfig, onSuccess: (c) => loaded(c.regions), onFailure: failed, key: 'config' });

/** What a live part says when the site has no config to read. */
export const noConfig = 'The site could not read its list of regions.';
