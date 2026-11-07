// What every browser test shares: a page that fails its test on a script
// error, or when the browser blocks a request for its policy or for CORS; a
// region's section of a page; and stopping and starting a region's pool.
import { test as base, expect, type Locator, type Page } from '@playwright/test';
import { HARNESS } from './stack.ts';

export { expect };

export const test = base.extend({
  page: async ({ page }, use) => {
    const problems: string[] = [];
    page.on('pageerror', (e) => problems.push(`page error: ${e.message}`));
    page.on('console', (m) => {
      if (/Content Security Policy|CORS|Access-Control/i.test(m.text())) {
        problems.push(m.text());
      }
    });
    await use(page);
    expect(problems, 'what the browser blocked or threw').toEqual([]);
  },
});

/** A page's section for one region, found by its heading. */
export const regionSection = (page: Page, name: string): Locator =>
  page.locator('section').filter({ has: page.getByRole('heading', { level: 2, name, exact: true }) });

/** Stops or starts a region's pool, as an outage would. */
export async function region(id: string, action: 'stop' | 'start'): Promise<void> {
  const res = await fetch(`${HARNESS}/regions/${id}/${action}`, { method: 'POST' });
  expect(res.status, `${action} ${id}`).toBe(204);
}
