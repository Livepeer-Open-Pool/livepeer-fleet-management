// The admin site, against two regions. The tests build on each other: Dave
// applies, is approved in one region and turned down in the other, asks for
// another server, and the operator then works with him; Alice's week, which
// the harness seeded, is then paid. They run in order.
import { card, codeAfter, dave, expect, mailbox, regionSection, signInAsOperator, test } from './admin.ts';
import { apply, toFleet } from './pool-api.ts';
import { OPERATOR_EMAIL, lastMonday } from './stack.ts';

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
