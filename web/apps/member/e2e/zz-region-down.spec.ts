// Named to run last: these tests stop a region's pool, and the site has to
// keep working with the region that is left. Each puts the region back when
// it is done.
import type { Page } from '@playwright/test';
import { alice, expect, region, regionSection, signInAs, test } from './member.ts';

test.describe.configure({ mode: 'serial' });

const unanswered = (page: Page) => page.getByRole('status').filter({ hasText: 'Not every region answered' });

test('the site shows what the region that is up says, and names the one that is down', async ({ page }) => {
  await region('eu-west', 'stop');
  try {
    await signInAs(page, alice);
    await expect(regionSection(page, 'US East')).toContainText('Member as Alice');
    await expect(regionSection(page, 'EU West')).toHaveCount(0);
    await expect(unanswered(page)).toContainText('EU West: EU West did not answer.');
    for (const path of ['/servers', '/earnings']) {
      await page.goto(path);
      await expect(regionSection(page, 'US East'), path).toBeVisible();
      await expect(regionSection(page, 'EU West'), path).toHaveCount(0);
      await expect(unanswered(page), path).toContainText('EU West');
    }
  } finally {
    await region('eu-west', 'start');
  }
});

test('signing in goes through the second region when the first is down', async ({ page }) => {
  await region('us-east', 'stop');
  try {
    await signInAs(page, alice);
    await expect(regionSection(page, 'EU West')).toContainText('Member as Alice');
    await expect(unanswered(page)).toContainText('US East');
  } finally {
    await region('us-east', 'start');
  }
});

test('everything is back once the regions are', async ({ page }) => {
  await signInAs(page, alice);
  await expect(regionSection(page, 'US East')).toContainText('Member as Alice');
  await expect(regionSection(page, 'EU West')).toContainText('Member as Alice');
  await expect(unanswered(page)).toHaveCount(0);
});
