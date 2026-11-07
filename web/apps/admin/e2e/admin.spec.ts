// The admin site, against two regions. The tests build on each other: Dave
// applies, is approved in one region and turned down in the other, asks for
// another server, and the operator then works with him; Alice's week, which
// the harness seeded, is then paid. They run in order.
import { codeAfter, expect, mailbox, test } from './admin.ts';
import { OPERATOR_EMAIL } from './stack.ts';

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
