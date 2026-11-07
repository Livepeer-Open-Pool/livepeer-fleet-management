// What every browser test shares: a page that fails its test on a script
// error, or when the browser blocks a request for its policy or for CORS; a
// browser wallet holding a test key; a member signed in; a region's section
// of a page; and stopping and starting a region's pool.
import { test as base, expect, type Locator, type Page } from '@playwright/test';
import { Wallet } from '@lfm/test-regions';
import { ALICE_KEY, BOB_KEY, CAROL_KEY, HARNESS } from './stack.ts';

export { expect };

export const alice = new Wallet(ALICE_KEY);
export const bob = new Wallet(BOB_KEY);
export const carol = new Wallet(CAROL_KEY);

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

/**
 * Gives the page a browser wallet that holds the key: the interface a wallet
 * extension injects (EIP-1193), answering with signatures the test makes.
 */
export async function useWallet(page: Page, wallet: Wallet): Promise<void> {
  await page.exposeFunction('testWalletSign', (message: string) => wallet.sign(message));
  await page.addInitScript((address) => {
    const text = (hex: string): string =>
      new TextDecoder().decode(Uint8Array.from(hex.slice(2).match(/../g) ?? [], (b) => Number.parseInt(b, 16)));
    const sign = (window as unknown as { testWalletSign: (m: string) => Promise<string> }).testWalletSign;
    Object.defineProperty(window, 'ethereum', {
      value: {
        request: ({ method, params }: { method: string; params?: readonly string[] }) => {
          if (method === 'eth_requestAccounts') {
            return Promise.resolve([address.toLowerCase()]);
          }
          if (method === 'personal_sign') {
            return sign(text(params?.[0] ?? '0x'));
          }
          return Promise.reject(new Error(`the test wallet does not do ${method}`));
        },
      },
    });
  }, wallet.address);
}

/** Opens path signed in with the wallet, as its owner would sign in. */
export async function signInAs(page: Page, wallet: Wallet, path = '/'): Promise<void> {
  await useWallet(page, wallet);
  await page.goto(path);
  await page.getByRole('button', { name: 'Sign in with your wallet' }).click();
  await expect(page.getByText(`Signed in as ${wallet.address}`)).toBeVisible();
}

/** A page's section for one region, found by its heading. */
export const regionSection = (page: Page, name: string): Locator =>
  page.locator('section').filter({ has: page.getByRole('heading', { level: 2, name, exact: true }) });

/** What the harness seeded in each region: member and application ids by name. */
export const seeded = async (): Promise<{ regions: Readonly<Record<string, Readonly<Record<string, string>>>> }> =>
  (await fetch(`${HARNESS}/seed`)).json() as Promise<{ regions: Readonly<Record<string, Readonly<Record<string, string>>>> }>;

/** Stops or starts a region's pool, as an outage would. */
export async function region(id: string, action: 'stop' | 'start'): Promise<void> {
  const res = await fetch(`${HARNESS}/regions/${id}/${action}`, { method: 'POST' });
  expect(res.status, `${action} ${id}`).toBe(204);
}
