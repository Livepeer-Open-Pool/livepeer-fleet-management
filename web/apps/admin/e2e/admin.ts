// What every browser test shares: a page that fails its test on a script
// error, or when the browser blocks a request for its policy or for CORS;
// the operator signed in; a region's section of a page; the mail the
// regions sent; and stopping and starting a region's pool.
import { test as base, expect, type Locator, type Page } from '@playwright/test';
import { Wallet } from '@lfm/test-regions';
import { DAVE_KEY, HARNESS } from './stack.ts';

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

interface Seeded {
  readonly operator: { readonly token: string; readonly role: string; readonly subject: string; readonly expires_at: string };
  readonly regions: Readonly<Record<string, { readonly alice: string }>>;
}

/** What the harness seeded: the operator's session, and each region's member ids. */
export const seeded = async (): Promise<Seeded> => (await fetch(`${HARNESS}/seed`)).json() as Promise<Seeded>;

/**
 * Opens path signed in as the operator. A region mails one code a minute, so
 * the tests share the session the harness signed in with, put where the
 * site keeps it; signing in has tests of its own.
 */
export async function signInAsOperator(page: Page, path = '/'): Promise<void> {
  const { operator } = await seeded();
  await page.addInitScript((session) => {
    localStorage.setItem('pool-admin:session', JSON.stringify(session));
  }, operator);
  await page.goto(path);
  await expect(page.getByText(`Signed in as ${operator.subject}`)).toBeVisible();
}

/** Dave, who applies during the tests. */
export const dave = new Wallet(DAVE_KEY);

/** A page's section for one region, found by its heading. */
export const regionSection = (page: Page, name: string): Locator =>
  page.locator('section').filter({ has: page.getByRole('heading', { level: 2, name, exact: true }) });

/** A card in a region's section, found by its heading. */
export const card = (page: Page, region: string, heading: string): Locator =>
  regionSection(page, region).getByRole('article').filter({ has: page.getByRole('heading', { name: heading, exact: true }) });

export interface Mail {
  readonly to: readonly string[];
  readonly subject: string;
  readonly text: string;
}

/** Every message the regions mailed, oldest first. */
export const mailbox = async (): Promise<Mail[]> => (await fetch(`${HARNESS}/mail`)).json() as Promise<Mail[]>;

/** The sign-in code in the first message after the first `after`, once it arrives. */
export async function codeAfter(after: number): Promise<string> {
  for (let i = 0; i < 100; i++) {
    const code = (await mailbox())
      .slice(after)
      .filter((m) => m.subject === 'Your Open Pool sign-in code')
      .map((m) => /\b(\d{6})\b/.exec(m.text)?.[1])
      .find((c) => c !== undefined);
    if (code !== undefined) {
      return code;
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error('no sign-in code was mailed');
}

/** Stops or starts a region's pool, as an outage would. */
export async function region(id: string, action: 'stop' | 'start'): Promise<void> {
  const res = await fetch(`${HARNESS}/regions/${id}/${action}`, { method: 'POST' });
  expect(res.status, `${action} ${id}`).toBe(204);
}
