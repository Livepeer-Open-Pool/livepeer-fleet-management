// The member site, against two regions, with a browser wallet. Alice is a
// member in both, Bob waits in both, and Carol applies during the tests.
import { alice, expect, regionSection, signInAs, test } from './member.ts';

test('asks a visitor to sign in, and says so when the browser has no wallet', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1, name: 'Sign in with your wallet' })).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Pages' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Sign in with your wallet' }).click();
  await expect(page.getByRole('alert')).toContainText('No Ethereum wallet was found in this browser.');
});

test('signs a member in and shows where they stand in each region', async ({ page }) => {
  await signInAs(page, alice);
  await expect(page).toHaveTitle('Overview · Open Pool members');
  await expect(page.getByRole('heading', { level: 1, name: 'Your overview' })).toBeVisible();
  for (const region of ['US East', 'EU West']) {
    const section = regionSection(page, region);
    await expect(section).toContainText('Member as Alice');
    await expect(section).toContainText('1 server, 1 registered with the pool’s fleet');
  }
  // The session survives a reload, and signing out ends it.
  await page.reload();
  await expect(page.getByText(`Signed in as ${alice.address}`)).toBeVisible();
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Sign in with your wallet' })).toBeVisible();
});
