// The admin site, against two regions. The tests build on each other: Dave
// applies, is approved in one region and turned down in the other, asks for
// another server, and the operator then works with him; Alice's week, which
// the harness seeded, is then paid. They run in order.
import { card, codeAfter, dave, expect, mailbox, regionSection, seeded, signInAsOperator, test } from './admin.ts';
import { OPERATOR_EMAIL, apply, asOperator, lastMonday, reportTests, requestServer, toFleet } from './stack.ts';

test.describe.configure({ mode: 'serial' });

test('signs the operator in with an emailed code, and refuses a wrong one', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1, name: 'Operator sign-in' })).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Pages' })).toHaveCount(0);
  const before = (await mailbox()).length;
  await page.getByLabel('Email').fill(OPERATOR_EMAIL);
  await page.getByRole('button', { name: 'Email me a code' }).click();
  await expect(page.getByRole('status')).toContainText('If that is the operator’s address, a code is on its way.');
  await page.getByLabel('Code').fill('000000');
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page.getByRole('alert')).toContainText('That code was not accepted');
  await page.getByLabel('Code').fill(await codeAfter(before));
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page.getByText(`Signed in as ${OPERATOR_EMAIL}`)).toBeVisible();
  await expect(page).toHaveTitle('Overview · Open Pool admin');

  // The session is kept in the browser, until the operator signs out.
  await page.reload();
  await expect(page.getByText(`Signed in as ${OPERATOR_EMAIL}`)).toBeVisible();
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Operator sign-in' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('heading', { level: 1, name: 'Operator sign-in' })).toBeVisible();
});

test('shows each region’s health and what waits for the operator', async ({ page }) => {
  await signInAsOperator(page);
  for (const region of ['US East', 'EU West']) {
    const section = regionSection(page, region);
    await expect(section).toContainText('The pool is reachable.');
    await expect(section).toContainText('No applications to decide');
    await expect(section).toContainText('No requests for servers to decide');
    await expect(section).toContainText(`Payout for the week of ${lastMonday()} to approve: 0.0425 ETH`);
    await expect(section).toContainText('Payout wallet: not configured.');
  }
  await expect(page.getByRole('status')).toHaveCount(0);
});

test('approves an application with what its server runs, and rejects one with a reason', async ({ page }) => {
  const shed = [{ label: 'shed-3090', gpus: [{ model: 'NVIDIA RTX 3090', count: 1 }] }];
  await apply('us-east', dave, 'Dave', shed);
  await apply('eu-west', dave, 'Dave', shed);
  await signInAsOperator(page);
  await page.getByRole('link', { name: 'Applications', exact: true }).click();
  await expect(page).toHaveTitle('Applications · Open Pool admin');

  const east = card(page, 'US East', 'Dave');
  await expect(east).toContainText(dave.address);
  await expect(east).toContainText('shed-3090: 1 × NVIDIA RTX 3090');
  // The image deployment needs two GPUs, which this server does not have.
  await expect(east.getByRole('checkbox', { name: /image/ })).toBeDisabled();
  await east.getByRole('checkbox', { name: /chat/ }).check();
  await east.getByRole('button', { name: 'Approve Dave' }).click();
  await expect(page.getByRole('status')).toContainText('Approved Dave in US East.');
  await expect(card(page, 'US East', 'Dave')).toHaveCount(0);
  // The pool registered his server with fleet control as his, running chat.
  await expect
    .poll(async () => (await toFleet<{ servers: { owner_id: string; deployments: string[] }[] }>('us-east', 'GET', '/v1/servers')).servers
      .filter((s) => s.deployments.includes('chat')).length)
    .toBe(2);

  await card(page, 'EU West', 'Dave').getByRole('button', { name: 'Reject' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByLabel('Reason').fill('We have enough 3090s in this region for now.');
  await dialog.getByRole('button', { name: 'Reject application' }).click();
  await expect(page.getByRole('status')).toContainText('Rejected Dave in EU West.');
  await expect(card(page, 'EU West', 'Dave')).toHaveCount(0);

  await page.getByLabel('Show').selectOption('rejected');
  await expect(card(page, 'EU West', 'Dave')).toContainText('We have enough 3090s in this region for now.');
  await expect(card(page, 'EU West', 'Dave').getByRole('button')).toHaveCount(0);
});

test('approves a member’s request for another server from the link mailed, and declines one', async ({ page }) => {
  const loft = await requestServer('us-east', dave, { label: 'loft-4090', gpus: [{ model: 'NVIDIA RTX 4090', count: 2 }] });
  await requestServer('us-east', dave, { label: 'attic-3060', gpus: [{ model: 'NVIDIA RTX 3060', count: 1 }] });
  const link = (await mailbox()).map((m) => /Review it: (\S+)/.exec(m.text)?.[1]).find((l) => l?.includes(`/server-requests/${loft}?`));
  expect(link).toBe(`http://127.0.0.1:18481/server-requests/${loft}?region=us-east`);

  await signInAsOperator(page, new URL(link!).pathname + new URL(link!).search);
  await expect(page).toHaveTitle('Server request · Open Pool admin');
  const request = card(page, 'US East', 'loft-4090');
  await expect(request).toContainText('Dave asks to add it.');
  await expect(request).toContainText('loft-4090: 2 × NVIDIA RTX 4090');
  await request.getByRole('checkbox', { name: /image/ }).check();
  await request.getByRole('button', { name: 'Approve loft-4090' }).click();
  await expect(page.getByRole('status')).toContainText('Approved loft-4090 for Dave in US East.');
  await expect(card(page, 'US East', 'loft-4090')).toContainText('approved');

  await page.getByRole('link', { name: 'Server requests', exact: true }).click();
  await card(page, 'US East', 'attic-3060').getByRole('button', { name: 'Decline' }).click();
  await page.getByRole('dialog').getByLabel('Reason').fill('Only one more server each this month.');
  await page.getByRole('dialog').getByRole('button', { name: 'Decline request' }).click();
  await expect(page.getByRole('status')).toContainText('Declined attic-3060 for Dave in US East.');
  await expect(card(page, 'US East', 'attic-3060')).toHaveCount(0);
  await expect(regionSection(page, 'EU West')).toContainText('No requests for servers wait for you.');
});

test('lists the members, bans one with a reason, and lifts the ban', async ({ page }) => {
  type Servers = { servers: { owner_id: string; instances: { deployment_id: string; hold: boolean; reason: string }[] }[] };
  const daveHeld = async (): Promise<boolean[]> => {
    const { members } = await asOperator<{ members: { id: string; display_name: string }[] }>('us-east', 'GET', '/v1/members');
    const id = members.find((m) => m.display_name === 'Dave')!.id;
    const { servers } = await toFleet<Servers>('us-east', 'GET', '/v1/servers');
    return servers.filter((s) => s.owner_id === `member:${id}`).flatMap((s) => s.instances.map((x) => x.hold));
  };
  await signInAsOperator(page);
  await page.getByRole('link', { name: 'Members', exact: true }).click();
  await expect(regionSection(page, 'US East').getByRole('row', { name: /Dave/ })).toContainText('active');
  await expect(regionSection(page, 'US East').getByRole('row', { name: /Alice/ })).toContainText('active');
  await expect(regionSection(page, 'EU West').getByRole('row', { name: /Dave/ })).toHaveCount(0);

  await regionSection(page, 'US East').getByRole('link', { name: 'Dave' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Dave' })).toBeVisible();
  await expect(page).toHaveURL(/\/members\/[0-9a-f]{12}\?region=us-east$/);
  await expect(page.getByRole('row', { name: /shed-3090/ })).toContainText('chat');
  await expect(page.getByRole('row', { name: /loft-4090/ })).toContainText('image');

  await page.getByRole('button', { name: 'Ban this member' }).click();
  await page.getByRole('dialog').getByLabel('Reason').fill('Served a modified image.');
  await page.getByRole('dialog').getByRole('button', { name: 'Ban member' }).click();
  await expect(page.getByText('Banned in US East: Served a modified image.')).toBeVisible();
  // The pool holds every instance of his servers out of rotation.
  await expect.poll(daveHeld, { timeout: 45_000 }).toEqual([true, true]);

  await page.getByRole('button', { name: 'Lift the ban' }).click();
  await expect(page.getByText('Active in US East.')).toBeVisible();
  await expect.poll(daveHeld, { timeout: 45_000 }).toEqual([false, false]);
});

test('retires a member’s server through the pool; the fleet pages refuse to retire it or change what it runs', async ({ page }) => {
  const { members } = await asOperator<{ members: { id: string; display_name: string; servers: { id: string; label: string }[] }[] }>(
    'us-east', 'GET', '/v1/members');
  const daves = members.find((m) => m.display_name === 'Dave')!;
  const loft = daves.servers.find((s) => s.label === 'loft-4090')!.id;
  await signInAsOperator(page, '/fleet/servers?region=us-east');
  const inFleet = page.getByRole('row', { name: new RegExp(loft) });
  await inFleet.getByRole('button', { name: 'Retire' }).click();
  await expect(inFleet.getByRole('alert')).toContainText(`server ${loft} is a member's: retire it on the member's page`);
  await inFleet.getByRole('textbox', { name: `What ${loft} runs` }).fill('chat');
  await inFleet.getByRole('button', { name: 'Change what it runs' }).click();
  await expect(inFleet.getByRole('alert')).toContainText(`server ${loft} is a member's, and the pool keeps what it runs`);

  await page.goto(`/members/${daves.id}?region=us-east`);
  await page.getByRole('row', { name: /loft-4090/ }).getByRole('button', { name: 'Retire loft-4090' }).click();
  await expect(page.getByRole('dialog')).toContainText('It finishes its sessions, then leaves the fleet.');
  await page.getByRole('dialog').getByRole('button', { name: 'Retire the server' }).click();
  await expect(page.getByRole('row', { name: /loft-4090/ })).toContainText('retired');
  await expect(page.getByRole('row', { name: /loft-4090/ }).getByRole('button')).toHaveCount(0);
  expect((await toFleet<{ retiring: boolean }>('us-east', 'GET', `/v1/servers/${loft}`)).retiring).toBe(true);
});

test('leaves a member out of a payout, puts them back, and approves it', async ({ page }) => {
  await signInAsOperator(page);
  await page.getByRole('link', { name: 'Payouts', exact: true }).click();
  const week = regionSection(page, 'EU West').getByRole('row', { name: new RegExp(lastMonday()) });
  await expect(week).toContainText('waiting for your approval');
  await expect(week).toContainText('0.0425 ETH');
  await expect(regionSection(page, 'EU West')).toContainText('Payout wallet: not configured.');
  await week.getByRole('link').click();
  await expect(page).toHaveURL(`/payouts/${lastMonday()}?region=eu-west`);
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(`The week of ${lastMonday()} in EU West`);

  const alice = () => page.getByRole('row', { name: /Alice/ });
  await expect(alice()).toContainText('0.0425 ETH');
  await alice().getByRole('checkbox', { name: 'Pay Alice' }).uncheck();
  await expect(alice()).toContainText('left out');
  await expect(page.getByText('Pays no one: 0 ETH.')).toBeVisible();
  // What the page shows is what the pool holds.
  await page.reload();
  await expect(alice()).toContainText('left out');
  await expect(alice().getByRole('checkbox', { name: 'Pay Alice' })).not.toBeChecked();
  await alice().getByRole('checkbox', { name: 'Pay Alice' }).check();
  await expect(alice()).toContainText('paid with the payout');
  await expect(page.getByText('Pays 1 member: 0.0425 ETH.')).toBeVisible();

  await page.getByRole('button', { name: 'Approve this payout' }).click();
  await expect(page.getByRole('dialog')).toContainText('1 payment, 0.0425 ETH in all, from EU West’s payout wallet.');
  await page.getByRole('dialog').getByRole('button', { name: 'Approve and pay' }).click();
  await expect(page.getByText(/Approved \d{4}-\d{2}-\d{2} \d{2}:\d{2} UTC by ops@open-pool\.test\./)).toBeVisible();
  await expect(page.getByRole('button', { name: 'Approve this payout' })).toHaveCount(0);
  await expect(alice().getByRole('checkbox', { name: 'Pay Alice' })).toBeDisabled();
  // EU West has no payout wallet, so the payment waits.
  await expect(alice()).toContainText('to pay');
});

test('finds the page of every link the pool mailed the operator', async ({ page }) => {
  const links = (await mailbox()).flatMap((m) => {
    const link = /Review it: (\S+)/.exec(m.text)?.[1];
    return link === undefined ? [] : [{ link, mail: m }];
  });
  // Alice's and Dave's applications in both regions, Dave's two requests, and both regions' payouts.
  expect(links.filter((l) => l.link.includes('/applications/'))).toHaveLength(4);
  expect(links.filter((l) => l.link.includes('/server-requests/'))).toHaveLength(2);
  expect(links.filter((l) => l.link.includes('/payouts/'))).toHaveLength(2);
  await signInAsOperator(page);
  for (const { link, mail } of links) {
    const url = new URL(link);
    expect(url.origin, link).toBe('http://127.0.0.1:18481');
    const region = url.searchParams.get('region') === 'us-east' ? 'US East' : 'EU West';
    await page.goto(url.pathname + url.search);
    if (url.pathname.startsWith('/applications/')) {
      const name = /application from (\S+) needs approval/.exec(mail.subject)?.[1] ?? '';
      await expect(card(page, region, name), link).toBeVisible();
    } else if (url.pathname.startsWith('/server-requests/')) {
      const label = /^- ([^:]+):/m.exec(mail.text)?.[1] ?? '';
      await expect(card(page, region, label), link).toBeVisible();
    } else {
      await expect(page.getByRole('heading', { level: 1 }), link).toHaveText(`The week of ${url.pathname.slice('/payouts/'.length)} in ${region}`);
      await expect(page.getByRole('row', { name: /Alice/ }), link).toBeVisible();
    }
  }
});

test('publishes one region’s own terms, and saves settings in every region', async ({ page }) => {
  await signInAsOperator(page);
  await page.getByRole('link', { name: 'Terms', exact: true }).click();
  await expect(regionSection(page, 'US East')).toContainText('The whole pool’s terms, version 1');
  await expect(regionSection(page, 'US East')).toContainText('US East has no terms of its own.');
  await page.getByRole('radio', { name: /One region’s own terms/ }).check();
  await page.getByRole('combobox', { name: 'Region' }).selectOption('us-east');
  await page.getByRole('textbox', { name: 'Text' }).fill('US East terms\n\nServers must be reachable around the clock.');
  await page.getByRole('button', { name: 'Publish' }).click();
  await expect(page.getByRole('status')).toContainText('Published in US East.');
  await expect(regionSection(page, 'US East')).toContainText('US East’s own terms, version 1');
  await expect(regionSection(page, 'US East')).toContainText('Servers must be reachable around the clock.');
  await expect(regionSection(page, 'EU West')).toContainText('EU West has no terms of its own.');

  await page.getByRole('link', { name: 'Settings', exact: true }).click();
  const east = regionSection(page, 'US East');
  await expect(east.getByLabel('Commission, in percent')).toHaveValue('15');
  await expect(east.getByRole('checkbox', { name: 'Payouts wait for your approval' })).toBeChecked();
  await east.getByLabel('Commission, in percent').fill('12.5');
  await east.getByRole('checkbox', { name: 'Save these settings in every region' }).check();
  await east.getByRole('button', { name: 'Save US East’s settings' }).click();
  await expect(page.getByRole('status')).toContainText('Saved in US East and EU West.');
  await expect(regionSection(page, 'EU West').getByLabel('Commission, in percent')).toHaveValue('12.5');
  expect((await asOperator<{ commission: string }>('eu-west', 'GET', '/v1/settings')).commission).toBe('0.125');
});

test('records what was done, and by whom', async ({ page }) => {
  await signInAsOperator(page);
  await page.getByRole('link', { name: 'Audit', exact: true }).click();
  const east = regionSection(page, 'US East').getByRole('table');
  const ban = east.getByRole('row', { name: /member\.ban\b/ }).first();
  await expect(ban).toContainText(OPERATOR_EMAIL);
  await expect(ban).toContainText('Served a modified image.');
  await expect(east.getByRole('row', { name: /application\.approve/ }).first()).toContainText(OPERATOR_EMAIL);
  await expect(east.getByRole('row', { name: /terms\.publish/ }).first()).toContainText(OPERATOR_EMAIL);
  // The harness approved Alice with the pool's API token.
  await expect(east.getByRole('row', { name: /application\.approve/ }).last()).toContainText('api token');
  await expect(regionSection(page, 'EU West').getByRole('row', { name: /payout\.approve/ })).toContainText(OPERATOR_EMAIL);
});

test('shows each region’s fleet through its pool, uploads a file a test sends, holds an instance out of rotation, and shows what a server’s tests found', async ({ page }) => {
  const alice = (await seeded()).regions['eu-west']!.alice;
  type Servers = { servers: { id: string; instances: { deployment_id: string; hold: boolean; rotation: string }[] }[] };
  const held = async () => (await toFleet<Servers>('eu-west', 'GET', '/v1/servers')).servers.find((s) => s.id === `${alice}-1`)?.instances[0];
  await signInAsOperator(page);
  await page.getByRole('link', { name: 'Deployments', exact: true }).click();
  await expect(page.getByRole('navigation', { name: 'Regions' }).getByRole('link', { name: 'US East' })).toHaveAttribute('aria-current', 'page');
  await expect(page.locator('section[aria-labelledby=deployments]').getByRole('row', { name: /image/ })).toBeVisible();
  // How far its rollout has got is fleet control's to say, through the pool.
  await expect(page.locator('section[aria-labelledby=deployments]').getByRole('row', { name: /image/ }).locator('.rollout')).toHaveText(/done|No server runs it/);
  // A file a test uploads goes to fleet control through the pool.
  const files = page.locator('section[aria-labelledby=test-files]');
  await files.getByLabel('A file to upload, at most 5 MB').setInputFiles({ name: 'photo.png', mimeType: 'image/png', buffer: Buffer.from('\x89PNG a photo') });
  await files.getByRole('button', { name: 'Upload', exact: true }).click();
  await expect(files.getByRole('status')).toContainText('Uploaded photo.png as sha256:');
  await expect(files.getByRole('row', { name: /photo\.png/ })).toContainText('image/png');

  await page.getByRole('link', { name: 'Servers', exact: true }).click();
  await page.getByRole('navigation', { name: 'Regions' }).getByRole('link', { name: 'EU West' }).click();
  await expect(page).toHaveURL('/fleet/servers?region=eu-west');
  const server = page.getByRole('row', { name: new RegExp(`${alice}-1`) });
  await expect(server).toContainText(`member:${alice}`);
  await server.getByRole('button', { name: 'Hold out' }).click();
  await expect(server).toContainText('out, held');
  expect(await held()).toMatchObject({ hold: true, rotation: 'out' });
  await server.getByRole('button', { name: 'Release' }).click();
  await expect(server.getByRole('button', { name: 'Hold out' })).toBeVisible();
  expect((await held())?.hold).toBe(false);

  // What a relay's test of the server found reaches the page through the pool.
  await reportTests('eu-west', [{
    id: 'e'.repeat(32), server_id: `${alice}-1`, deployment_id: (await held())!.deployment_id,
    at: new Date().toISOString().replace(/\.\d+Z$/, 'Z'), ok: false, latency_ms: 5000, detail: 'no answer in 5s',
  }]);
  await server.getByRole('button', { name: 'Tests' }).click();
  await expect(page.getByRole('region', { name: `Tests of ${alice}-1` }).locator('tbody tr')).toHaveText([/failed\s*5000 ms\s*no answer in 5s$/]);
});
