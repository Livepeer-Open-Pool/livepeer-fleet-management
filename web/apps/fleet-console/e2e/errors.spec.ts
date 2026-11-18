// The shared fixture fails a test on a page error; this test makes one, so
// it uses Playwright's own page.
import { expect, test } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { CONTROL_LOG } from './stack.ts';

test('an error in the console reaches fleet control’s log, before sign-in, with its page and not its query', async ({ page }) => {
  await page.goto('/deployments?token=not-for-the-log');
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
  await page.evaluate(() => {
    setTimeout(() => {
      throw new Error('thrown by the browser test');
    }, 0);
  });

  const reported = (): Record<string, unknown> | undefined =>
    readFileSync(CONTROL_LOG, 'utf8')
      .split('\n')
      .filter((line) => line.includes('"event":"client_error"'))
      .map((line) => JSON.parse(line) as Record<string, unknown>)
      .find((line) => line['message'] === 'thrown by the browser test');
  await expect.poll(reported).toMatchObject({ level: 'WARN', app: 'fleet-console', page: '/deployments', component: 'fleet-control' });
  expect(String(reported()?.['stack'])).toContain('thrown by the browser test');
  expect(readFileSync(CONTROL_LOG, 'utf8')).not.toContain('not-for-the-log');
});
