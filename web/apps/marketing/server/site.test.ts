import { describe, expect, it } from 'vitest';
import { createApp, robots, sitemap, staticPaths } from './site.ts';

const config = {
  regions: [
    { id: 'us-east', name: 'US East', api: 'https://us-east.pool.example' },
    { id: 'eu-west', name: 'EU West', api: 'https://eu-west.pool.example' },
  ],
  member_site: 'https://members.open-pool.example',
  origin: 'https://open-pool.example',
};
const app = createApp({ config, components: undefined });
const page = async (path: string): Promise<{ status: number; text: string }> => {
  const res = await app.fetch(new Request(`http://localhost${path}`));
  return { status: res.status, text: (await res.text()).replace(/<!--.*?-->/g, '') };
};

describe('the public pages, rendered on the server', () => {
  it('renders every page it prerenders, with its own title and heading', async () => {
    const titles: Record<string, string> = {
      '/': 'Open Pool: earn ETH with your GPU on Livepeer',
      '/how-it-works/': 'How it works · Open Pool',
      '/deployments/': 'Deployments and prices · Open Pool',
      '/leaderboard/': 'Leaderboard · Open Pool',
      '/terms/': 'Terms · Open Pool',
      '/connect/': 'Connect a server · Open Pool',
      '/join/': 'Join · Open Pool',
    };
    expect([...staticPaths].sort()).toEqual(Object.keys(titles).sort());
    for (const [path, title] of Object.entries(titles)) {
      const p = await page(path);
      expect(p.status, path).toBe(200);
      expect(p.text, path).toContain(`<title>${title}</title>`);
      expect(p.text, path).toMatch(/<h1[^>]*>[^<]+<\/h1>/);
      expect(p.text, path).toContain('<meta name="description"');
    }
  });

  it('marks the page the navigation is on', async () => {
    expect((await page('/how-it-works/')).text).toMatch(/<a href="\/how-it-works\/" aria-current="page">How it works<\/a>/);
  });

  it('says, in each live part, what it shows once scripts run', async () => {
    const home = (await page('/')).text;
    expect(home).toContain('Each region’s commission, and whether it takes applications, load here.');
    expect(home).toContain('Whether each region is answering loads here.');
    expect((await page('/deployments/')).text).toContain('Each region’s deployments and prices load here.');
    expect((await page('/leaderboard/')).text).toContain('The leaderboard loads here.');
    expect((await page('/terms/')).text).toContain('The terms in force load here.');
  });

  it('works out an example payout in prose, without scripts', async () => {
    expect((await page('/how-it-works/')).text).toContain('For example: a week’s pot is 1 ETH and the commission is 15%');
  });

  it('sends people to the member site to apply', async () => {
    expect((await page('/join/')).text).toContain('<a href="https://members.open-pool.example/apply">Go to the member site and apply</a>');
  });

  it('answers an address that is no page with 404 and a way back', async () => {
    const p = await page('/nowhere/');
    expect(p.status).toBe(404);
    expect(p.text).toContain('There is no page at this address');
    expect(p.text).toContain('<a href="/">Go to the home page</a>');
  });
});

describe('what search engines read', () => {
  it('names each page’s canonical address', async () => {
    for (const path of staticPaths) {
      expect((await page(path)).text, path).toContain(`<link rel="canonical" href="https://open-pool.example${path}"`);
    }
  });

  it('describes the pool as an organization on the home page only', async () => {
    const ld = /<script type="application\/ld\+json"[^>]*>(.*?)<\/script>/s.exec((await page('/')).text)?.[1];
    expect(JSON.parse(ld ?? 'null')).toEqual({
      '@context': 'https://schema.org',
      '@type': 'Organization',
      name: 'Open Pool',
      url: 'https://open-pool.example/',
      description: expect.stringContaining('Livepeer'),
    });
    expect((await page('/terms/')).text).not.toContain('application/ld+json');
  });

  it('lists every page in the sitemap, by its canonical address', () => {
    const xml = sitemap(config);
    expect(xml).toMatch(/^<\?xml version="1.0" encoding="UTF-8"\?>\n<urlset xmlns="http:\/\/www.sitemaps.org\/schemas\/sitemap\/0.9">/);
    expect([...xml.matchAll(/<loc>([^<]+)<\/loc>/g)].map((m) => m[1])).toEqual(staticPaths.map((p) => `https://open-pool.example${p}`));
  });

  it('lets every crawler in, and names the sitemap', () => {
    expect(robots(config)).toBe('User-agent: *\nAllow: /\n\nSitemap: https://open-pool.example/sitemap.xml\n');
  });

  it('keeps the 404 page out of the index', async () => {
    expect((await page('/nowhere/')).text).toContain('<meta name="robots" content="noindex"');
  });
});
