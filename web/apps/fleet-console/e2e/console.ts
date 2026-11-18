// What every browser test shares: a page that fails its test on a script
// error, or when the browser blocks a request for its policy or for CORS;
// signing in; and calls to the tests' fleet control.
import { test as base, expect, type APIRequestContext, type Page } from '@playwright/test';
import { API_TOKEN, CONTROL_URL, RELAY_TOKEN } from './stack.ts';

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

/** Opens path and signs in with the operator's token. */
export async function signIn(page: Page, path = '/'): Promise<void> {
  await page.goto(path);
  await page.getByLabel('API token').fill(API_TOKEN);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('button', { name: 'Sign out' })).toBeVisible();
}

/** A Control API call as the operator, which must succeed. */
export async function operator(request: APIRequestContext, method: 'PUT' | 'POST', path: string, data: unknown): Promise<void> {
  const res = await request.fetch(`${CONTROL_URL}${path}`, { method, headers: { Authorization: `Bearer ${API_TOKEN}` }, data });
  expect(res.ok(), `${method} ${path}: ${await res.text()}`).toBe(true);
}

/** Usage records, delivered as a relay delivers them. */
export async function deliverUsage(request: APIRequestContext, records: readonly unknown[]): Promise<void> {
  const res = await request.post(`${CONTROL_URL}/v1/relay/usage`, {
    headers: { Authorization: `Bearer ${RELAY_TOKEN}` },
    data: { records },
  });
  expect(res.ok(), await res.text()).toBe(true);
}

/** Test results, reported as a relay reports them. */
export async function reportTests(request: APIRequestContext, results: readonly unknown[]): Promise<void> {
  const res = await request.post(`${CONTROL_URL}/v1/relay/test-results`, {
    headers: { Authorization: `Bearer ${RELAY_TOKEN}` },
    data: { results },
  });
  expect(res.ok(), await res.text()).toBe(true);
}

/** A deployment as the Control API takes it, pinned to a made-up digest. */
export const deployment = (id: string, more: Record<string, unknown> = {}) => ({
  id,
  capability: 'llm',
  image: `registry.example.com/${id}@sha256:${'a'.repeat(64)}`,
  command: [],
  env: [],
  port: 8000,
  gpus: 'all',
  shm_size: '',
  cache_path: '',
  mode: 'single-shot',
  capacity: 1,
  price_usd: '0.001',
  price_unit: 'request',
  events_path: '',
  envelope: '',
  ...more,
});
