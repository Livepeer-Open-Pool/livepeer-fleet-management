// Where the public site's browser tests run their regions, harness and site.
// The other sites' tests use ports of their own.
import { poolURL as poolOf, regionsClient, type Stack } from '@lfm/test-regions';

export { lastMonday } from '@lfm/test-regions';

export const SITE_ORIGIN = 'http://127.0.0.1:18501';
export const MEMBER_SITE = 'https://members.open-pool.test';

export const STACK: Stack = {
  harness: 'http://127.0.0.1:18500',
  regions: [
    { id: 'us-east', name: 'US East', control: '127.0.0.1:18502', pool: '127.0.0.1:18503' },
    { id: 'eu-west', name: 'EU West', control: '127.0.0.1:18504', pool: '127.0.0.1:18505' },
  ],
  site: SITE_ORIGIN,
  signInHost: 'member.open-pool.test',
};

export const HARNESS = STACK.harness;
export const REGIONS = STACK.regions;
export const poolURL = (id: string): string => poolOf(STACK, id);
export const { asOperator } = regionsClient(STACK);

/** The site's config, as the build and its server read it. */
export const siteConfig = JSON.stringify({
  regions: REGIONS.map((r) => ({ id: r.id, name: r.name, api: poolURL(r.id) })),
  member_site: MEMBER_SITE,
  origin: SITE_ORIGIN,
});
