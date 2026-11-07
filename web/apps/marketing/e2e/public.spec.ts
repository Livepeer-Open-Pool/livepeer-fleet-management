// The public site, against two regions: Alice is a member in both, with last
// week paid 0.0425 ETH in each, and EU West has terms of its own.
import { expect, regionSection, test } from './public.ts';
import { MEMBER_SITE, SITE_ORIGIN, lastMonday } from './stack.ts';

test('says what the pool is, and shows each region’s terms of payout live', async ({ page }) => {
  const response = await page.goto('/');
  expect(response?.status()).toBe(200);
  await expect(page).toHaveTitle('Open Pool: earn ETH with your GPU on Livepeer');
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Put your GPU to work on Livepeer, and get paid in ETH');
  const facts = page.getByRole('table', { name: 'The pool’s regions' });
  for (const region of ['US East', 'EU West']) {
    const row = facts.getByRole('row', { name: new RegExp(region) });
    await expect(row).toContainText('open');
    await expect(row).toContainText('15%');
    await expect(row).toContainText('approved by the operator, then sent');
  }
  // Every page's footer says which regions are answering.
  await expect(page.getByRole('list', { name: 'The pool’s regions' }).getByRole('listitem')).toHaveText([/US East\s+up/, /EU West\s+up/]);
});

test('is readable without scripts: the pages are files, and the live parts say what they will show', async ({ browser }) => {
  const context = await browser.newContext({ javaScriptEnabled: false });
  const page = await context.newPage();
  await page.goto('/how-it-works/');
  await expect(page.getByRole('heading', { level: 1, name: 'How Open Pool works' })).toBeVisible();
  await expect(page.getByText('For example: a week’s pot is 1 ETH and the commission is 15%')).toBeVisible();
  await expect(page.getByText('Each region’s commission, and whether it takes applications, load here.')).toBeVisible();
  await expect(page.getByText('Whether each region is answering loads here.')).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Pages' }).getByRole('link', { name: 'How it works' })).toHaveAttribute('aria-current', 'page');
  await context.close();
});

test('lists each region’s deployments with their prices, and the servers serving them now', async ({ page }) => {
  await page.goto('/deployments/');
  await expect(page).toHaveTitle('Deployments and prices · Open Pool');
  for (const region of ['US East', 'EU West']) {
    const table = regionSection(page, region).getByRole('table', { name: `Deployments served in ${region}` });
    const chat = table.getByRole('row', { name: /chat/ });
    await expect(chat).toContainText('$0.001 per request');
    await expect(chat).toContainText('1 GPU');
    await expect(chat).toContainText('1 server');
    await expect(table.getByRole('row', { name: /image/ })).toContainText('2 GPUs');
    await expect(table.getByRole('row', { name: /image/ })).toContainText('0 servers');
  }
});

test('ranks members by what they earned, added up across regions, for last week or since the pool began', async ({ page }) => {
  await page.goto('/leaderboard/');
  const alice = page.getByRole('table', { name: 'Members by what they earned' }).getByRole('row', { name: /Alice/ });
  // 0.0425 ETH in each region.
  await expect(alice).toContainText('0.085 ETH');
  await expect(alice).toContainText('EU West, US East');
  await expect(page.getByText(`US East: the week of ${lastMonday()}.`)).toBeVisible();
  await page.getByRole('radio', { name: 'since the pool began' }).check();
  await expect(alice).toContainText('0.085 ETH');
  await expect(alice.getByRole('cell').first()).toHaveText('1');
  await expect(page.getByText(`US East: the week of ${lastMonday()}.`)).toHaveCount(0);
});

test('shows the terms in force: the pool’s once, and each region’s own', async ({ page }) => {
  await page.goto('/terms/');
  await expect(page.getByRole('heading', { level: 2, name: 'The pool’s terms' })).toHaveCount(1);
  await expect(page.getByText('Serve what you are assigned.')).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: 'EU West’s own terms' })).toBeVisible();
  await expect(page.getByText('Servers in this region must be located in it.')).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: 'US East’s own terms' })).toHaveCount(0);
});

test('answers questions about connecting one at a time, and sends people to the member site to apply', async ({ page }) => {
  await page.goto('/connect/');
  await page.getByText('Which ports do I open?').click();
  await expect(page.getByText('The fleet agent dials out to the pool’s relays')).toBeVisible();
  await page.getByText('What does my server run?').click();
  await expect(page.getByText('The fleet agent dials out to the pool’s relays')).toBeHidden();
  await page.getByRole('navigation', { name: 'Pages' }).getByRole('link', { name: 'Join' }).click();
  await expect(page).toHaveURL('/join/');
  await expect(page.getByRole('link', { name: 'Go to the member site and apply' })).toHaveAttribute('href', `${MEMBER_SITE}/apply`);
});

test('answers an address that is no page with 404 and a way back', async ({ page }) => {
  const response = await page.goto('/nowhere/');
  expect(response?.status()).toBe(404);
  await expect(page.getByRole('heading', { level: 1, name: 'There is no page at this address' })).toBeVisible();
  await page.getByRole('link', { name: 'Go to the home page' }).click();
  await expect(page).toHaveURL('/');
});

test('tells search engines every page, by its canonical address', async ({ page, request }) => {
  const sitemap = await request.get('/sitemap.xml');
  expect(sitemap.status()).toBe(200);
  expect(sitemap.headers()['content-type']).toContain('application/xml');
  expect(await sitemap.text()).toContain(`<loc>${SITE_ORIGIN}/leaderboard/</loc>`);
  expect(await (await request.get('/robots.txt')).text()).toContain(`Sitemap: ${SITE_ORIGIN}/sitemap.xml`);
  await page.goto('/terms/');
  await expect(page.locator('link[rel="canonical"]')).toHaveAttribute('href', `${SITE_ORIGIN}/terms/`);
});
