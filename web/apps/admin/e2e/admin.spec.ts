// The admin site, against two regions. The tests build on each other: Dave
// applies, is approved in one region and turned down in the other, asks for
// another server, and the operator then works with him; Alice's week, which
// the harness seeded, is then paid. They run in order.
import { codeAfter, expect, mailbox, regionSection, signInAsOperator, test } from './admin.ts';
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
