// The member site, against two regions, with a browser wallet. Alice is a
// member in both, Bob waits in both, and Carol applies during the tests.
import { alice, bob, carol, expect, regionSection, signInAs, test } from './member.ts';
import { asOperator } from './stack.ts';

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

test('shows an applicant that their application is waiting', async ({ page }) => {
  await signInAs(page, bob);
  for (const region of ['US East', 'EU West']) {
    await expect(regionSection(page, region)).toContainText('Your application as Bob is waiting for the operator.');
  }
});

test('takes an application: the region’s terms, a signature, and it is waiting', async ({ page }) => {
  await asOperator('eu-west', 'POST', '/v1/terms', { scope: 'regional', body: 'EU West terms.\n\nServers in this region must be located in it.' });
  await signInAs(page, carol);
  await expect(regionSection(page, 'EU West')).toContainText('You have not applied in EU West.');
  await regionSection(page, 'EU West').getByRole('link', { name: 'Apply to EU West' }).click();
  await expect(page).toHaveURL('/apply?region=eu-west');
  await expect(page).toHaveTitle('Apply · Open Pool members');
  await expect(page.getByLabel('Region')).toHaveValue('eu-west');
  await expect(page.getByText('Open Pool’s terms, version 1')).toBeVisible();
  await expect(page.getByText('EU West’s own terms, version 1')).toBeVisible();
  await expect(page.getByText('Servers in this region must be located in it.')).toBeVisible();

  await page.getByLabel('Display name').fill('Carol');
  const first = page.getByRole('group', { name: 'Server 1' });
  await first.getByLabel('Name for this server').fill('closet-3090');
  await first.getByLabel('GPU model').fill('NVIDIA RTX 3090');
  await first.getByLabel('How many').fill('1');
  await page.getByRole('button', { name: 'Add another server' }).click();
  const second = page.getByRole('group', { name: 'Server 2' });
  await second.getByLabel('Name for this server').fill('attic-4090');
  await second.getByLabel('GPU model').fill('NVIDIA RTX 4090');
  await second.getByLabel('How many').fill('2');
  // The browser will not send it without the terms accepted.
  await page.getByRole('button', { name: 'Sign and send application' }).click();
  await expect(page.getByRole('status')).toHaveCount(0);
  await page.getByLabel('I have read these terms and accept them').check();
  await page.getByRole('button', { name: 'Sign and send application' }).click();
  await expect(page.getByRole('status')).toContainText('Your application was sent.');
  await expect(page.getByRole('status')).toContainText('You applied in EU West as Carol, with 2 servers.');

  // The pool keeps what she signed: both servers, and both terms by version.
  const { applications } = await asOperator<{ applications: { address: string; servers: unknown; message: string }[] }>('eu-west', 'GET', '/v1/applications?status=pending');
  const hers = applications.find((a) => a.address === carol.address)!;
  expect(hers.servers).toEqual([
    { label: 'closet-3090', gpus: [{ model: 'NVIDIA RTX 3090', count: 1 }] },
    { label: 'attic-4090', gpus: [{ model: 'NVIDIA RTX 4090', count: 2 }] },
  ]);
  expect(hers.message).toContain('Regional terms: version 1');

  await page.getByRole('link', { name: 'Go to your overview' }).click();
  await expect(regionSection(page, 'EU West')).toContainText('Your application as Carol is waiting for the operator.');
  await expect(regionSection(page, 'US East')).toContainText('You have not applied in US East.');
});
