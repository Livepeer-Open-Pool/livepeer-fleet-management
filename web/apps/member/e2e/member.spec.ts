// The member site, against two regions, with a browser wallet. Alice is a
// member in both, Bob waits in both, and Carol applies during the tests.
import { alice, bob, carol, expect, regionSection, seeded, signInAs, test } from './member.ts';
import { asOperator, lastMonday, toFleet } from './stack.ts';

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

test('shows a member’s servers, what they run, and the tests the fleet ran', async ({ page }) => {
  await signInAs(page, alice);
  await page.getByRole('link', { name: 'Servers', exact: true }).click();
  await expect(page).toHaveURL('/servers');
  await expect(page).toHaveTitle('Servers · Open Pool members');
  const server = regionSection(page, 'US East').getByRole('article').filter({ has: page.getByRole('heading', { name: 'alice-big' }) });
  await expect(server).toContainText('1 × NVIDIA RTX 4090');
  await expect(server).toContainText('Connected, serving 1 session.');
  await expect(server.getByRole('table', { name: 'What it runs' }).getByRole('row', { name: /chat/ })).toContainText(/in rotation|on probation|out of rotation/);
  await expect(server.getByRole('table', { name: 'Recent tests' }).getByRole('row', { name: /chat/ })).toContainText('passed');
});

test('takes a new credential for a server, and shows it and the command that starts the agent once', async ({ page }) => {
  await signInAs(page, alice, '/servers');
  const server = regionSection(page, 'EU West').getByRole('article').filter({ has: page.getByRole('heading', { name: 'alice-big' }) });
  await server.getByRole('button', { name: 'Take a new credential' }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('heading', { name: 'Replace the credential of alice-big?' })).toBeVisible();
  await dialog.getByRole('button', { name: 'Replace the credential' }).click();
  const fresh = page.getByRole('region', { name: 'The credential for alice-big' });
  await expect(fresh).toContainText('This is shown once.');
  await expect(fresh.locator('code.secret')).toHaveText(/^[0-9a-f]{64}$/);
  const credential = (await fresh.locator('code.secret').textContent()) ?? '';
  await expect(fresh.locator('code.command')).toContainText(`-e FLEET_CREDENTIAL=${credential} `);
  await expect(fresh.locator('code.command')).toContainText('registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0');
  await fresh.getByRole('button', { name: 'I have saved it' }).click();
  await expect(fresh).toHaveCount(0);
  await page.reload();
  await expect(regionSection(page, 'EU West').getByRole('article')).toHaveCount(1);
  await expect(page.getByText(credential)).toHaveCount(0);
});

test('asks for another server, which waits for the operator', async ({ page }) => {
  await signInAs(page, alice, '/servers');
  const east = regionSection(page, 'US East');
  const form = east.getByRole('form', { name: 'Ask for another server in US East' });
  await form.getByLabel('Name for this server').fill('shed-3090');
  await form.getByLabel('GPU model').fill('NVIDIA RTX 3090');
  await form.getByLabel('How many').fill('1');
  await form.getByRole('button', { name: 'Ask for this server' }).click();
  await expect(east.getByRole('table', { name: 'Servers you asked for' }).getByRole('row', { name: /shed-3090/ })).toContainText('waiting for the operator');
  await expect(regionSection(page, 'EU West').getByRole('table', { name: 'Servers you asked for' })).toHaveCount(0);
});

test('shows earnings week by week, and where each payment stands', async ({ page }) => {
  await signInAs(page, alice);
  await page.getByRole('link', { name: 'Earnings', exact: true }).click();
  await expect(page).toHaveTitle('Earnings · Open Pool members');
  const week = (region: string) => regionSection(page, region).getByRole('row', { name: new RegExp(lastMonday()) });
  for (const region of ['US East', 'EU West']) {
    // Her servers served $0.10; the week's 0.05 ETH less the pool's 15% is hers.
    await expect(week(region)).toContainText('$0.10');
    await expect(week(region)).toContainText('0.0425 ETH');
    await expect(week(region)).toContainText('waiting for the operator’s approval');
  }
  // The operator approves EU West's payout. It has no payout wallet, so the payment waits to be sent.
  await asOperator('eu-west', 'POST', `/v1/payouts/${lastMonday()}/approve`, {});
  await page.reload();
  await expect(week('EU West')).toContainText('approved, to be paid');
  await expect(week('US East')).toContainText('waiting for the operator’s approval');
});

test('removes a server, which finishes its sessions and leaves the fleet', async ({ page }) => {
  const id = `${(await seeded()).regions['eu-west']!['alice']!}-1`;
  await signInAs(page, alice, '/servers');
  const server = regionSection(page, 'EU West').getByRole('article').filter({ has: page.getByRole('heading', { name: 'alice-big' }) });
  await server.getByRole('button', { name: 'Remove this server' }).click();
  await expect(page.getByRole('dialog')).toContainText('It finishes its sessions, then leaves the fleet.');
  await page.getByRole('dialog').getByRole('button', { name: 'Remove the server' }).click();
  await expect(server).toContainText('Removed: it finishes its sessions, then leaves the fleet.');
  await expect(server.getByRole('button')).toHaveCount(0);
  expect((await toFleet<{ retiring: boolean }>('eu-west', 'GET', `/v1/servers/${id}`)).retiring).toBe(true);
});

test('shows the page for an address that is not one', async ({ page }) => {
  await signInAs(page, alice, '/nowhere');
  await expect(page.getByRole('heading', { level: 1, name: 'There is no page at this address' })).toBeVisible();
  await expect(page).toHaveTitle('Page not found · Open Pool members');
});
