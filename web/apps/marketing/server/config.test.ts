import { describe, expect, it } from 'vitest';
import { siteConfig } from './config.ts';

const regions = [{ id: 'us-east', name: 'US East', api: 'https://us-east.pool.example' }];

describe("the public site's config", () => {
  it('is SITE_CONFIG when that is set', () => {
    const config = { regions, member_site: 'https://members.open-pool.example', origin: 'https://open-pool.example' };
    expect(siteConfig({ SITE_CONFIG: JSON.stringify(config) })).toEqual(config);
  });

  it('is put together from the regions the other sites take, the member site and its own origin', () => {
    expect(
      siteConfig({
        POOL_REGIONS: JSON.stringify(regions),
        MEMBER_SITE: 'https://members.open-pool.example',
        SITE_ORIGIN: 'https://open-pool.example',
      }),
    ).toEqual({ regions, member_site: 'https://members.open-pool.example', origin: 'https://open-pool.example' });
  });

  it('is the development config when the environment gives none', () => {
    expect(siteConfig({}).regions.length).toBeGreaterThan(0);
  });

  it('says which setting is wrong, by the name the operator set it under', () => {
    expect(() => siteConfig({ POOL_REGIONS: JSON.stringify(regions), SITE_ORIGIN: 'https://open-pool.example' })).toThrow(/MEMBER_SITE/);
    expect(() => siteConfig({ POOL_REGIONS: JSON.stringify(regions), MEMBER_SITE: 'https://members.open-pool.example' })).toThrow(
      /SITE_ORIGIN/,
    );
    expect(() =>
      siteConfig({ POOL_REGIONS: 'us-east', MEMBER_SITE: 'https://members.open-pool.example', SITE_ORIGIN: 'https://open-pool.example' }),
    ).toThrow(/POOL_REGIONS/);
    expect(() =>
      siteConfig({ POOL_REGIONS: '[]', MEMBER_SITE: 'https://members.open-pool.example', SITE_ORIGIN: 'https://open-pool.example' }),
    ).toThrow(/POOL_REGIONS/);
    expect(() => siteConfig({ SITE_CONFIG: '{"regions":[]}' })).toThrow(/SITE_CONFIG/);
  });
});
