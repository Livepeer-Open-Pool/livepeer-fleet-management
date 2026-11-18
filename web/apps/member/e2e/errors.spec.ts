// The shared fixture fails a test on a page error; this test makes one, so
// it uses Playwright's own page.
import { reportedError } from '@lfm/test-regions';
import { expect, test } from '@playwright/test';

const logs = new URL('../test-results/regions/', import.meta.url).pathname;

test('an error in the site reaches the log of its first region’s pool, with its page and not its query', async ({ page }) => {
  const message = `thrown by the member site’s browser test at ${String(Date.now())}`;
  await page.goto('/servers?code=not-for-the-log');
  await page.waitForLoadState('networkidle');
  await page.evaluate((thrown) => {
    setTimeout(() => {
      throw new Error(thrown);
    }, 0);
  }, message);

  await expect.poll(() => reportedError(logs, 'us-east', message)).toMatchObject({ level: 'WARN', app: 'member', page: '/servers' });
  expect(JSON.stringify(reportedError(logs, 'us-east', message))).not.toContain('not-for-the-log');
});
