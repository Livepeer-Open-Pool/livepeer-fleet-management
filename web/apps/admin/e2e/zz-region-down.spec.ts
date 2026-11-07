// Named to run last: these tests stop a region's pool, and the site has to
// keep working with the region that is left. Each puts the region back when
// it is done.
import { codeAfter, expect, mailbox, region, regionSection, signInAsOperator, test } from './admin.ts';
import { OPERATOR_EMAIL } from './stack.ts';

test.describe.configure({ mode: 'serial' });

const unanswered = (page: import('@playwright/test').Page) => page.getByRole('status').filter({ hasText: 'Not every region answered' });

test('the operator still works in the region that is up, and is told where something was not done', async ({ page }) => {
  await region('eu-west', 'stop');
  try {
    await signInAsOperator(page);
    await expect(regionSection(page, 'US East')).toContainText('The pool is reachable.');
    await expect(regionSection(page, 'EU West')).toHaveCount(0);
    await expect(unanswered(page)).toContainText('EU West: EU West did not answer.');
    for (const path of ['/applications', '/server-requests', '/members', '/payouts', '/terms', '/settings', '/audit']) {
      await page.goto(path);
      await expect(regionSection(page, 'US East'), path).toBeVisible();
      await expect(unanswered(page), path).toContainText('EU West');
    }

    // Saving in every region is done where it can be, and says where it was not.
    await page.goto('/settings');
    const east = regionSection(page, 'US East');
    await east.getByLabel('Commission, in percent').fill('15');
    await east.getByRole('checkbox', { name: 'Save these settings in every region' }).check();
    await east.getByRole('button', { name: 'Save US East’s settings' }).click();
    await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toHaveText('Saved in US East.');
    await expect(page.getByRole('alert')).toContainText('Not done in every region');
    await expect(page.getByRole('alert')).toContainText('EU West: EU West did not answer.');
  } finally {
    await region('eu-west', 'start');
  }
});

test('signing in goes through the second region when the first is down', async ({ page }) => {
  await region('us-east', 'stop');
  // A region mails one code a minute; starting it again forgets the code the harness asked for.
  await region('eu-west', 'stop');
  await region('eu-west', 'start');
  try {
    await page.goto('/');
    const before = (await mailbox()).length;
    await page.getByLabel('Email').fill(OPERATOR_EMAIL);
    await page.getByRole('button', { name: 'Email me a code' }).click();
    await page.getByLabel('Code').fill(await codeAfter(before));
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
    await expect(page.getByText(`Signed in as ${OPERATOR_EMAIL}`)).toBeVisible();
    await expect(regionSection(page, 'EU West')).toContainText('The pool is reachable.');
    await expect(unanswered(page)).toContainText('US East');
  } finally {
    await region('us-east', 'start');
  }
});

test('everything is back once the regions are', async ({ page }) => {
  await signInAsOperator(page);
  await expect(regionSection(page, 'US East')).toContainText('The pool is reachable.');
  await expect(regionSection(page, 'EU West')).toContainText('The pool is reachable.');
  await expect(unanswered(page)).toHaveCount(0);
});
