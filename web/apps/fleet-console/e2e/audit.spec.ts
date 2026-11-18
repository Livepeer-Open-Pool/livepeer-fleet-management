import { CONTROL_URL, API_TOKEN } from './stack.ts';
import { expect, test } from './console.ts';

test('shows who changed what, newest first: a named operator’s change under their name', async ({ page, request }) => {
  const added = await request.post(`${CONTROL_URL}/v1/operators`, { headers: { Authorization: `Bearer ${API_TOKEN}` }, data: { name: 'audit-eli' } });
  expect(added.ok(), await added.text()).toBe(true);
  const { token } = (await added.json()) as { token: string };

  // Eli signs in and adds a server.
  await page.goto('/');
  await page.getByLabel('API token').fill(token);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.locator('header .me')).toHaveText('Signed in as audit-eli');
  await page.getByLabel('Name').fill('audit-gpu-1');
  await page.getByRole('button', { name: 'Add server' }).click();
  await expect(page.getByRole('heading', { name: 'The credential of audit-gpu-1' })).toBeVisible();
  const credential = (await page.locator('code.secret').textContent()) ?? 'none shown';
  await page.getByRole('button', { name: 'Done' }).click();

  await page.getByRole('link', { name: 'Audit log' }).click();
  await expect(page).toHaveTitle('Audit log · Fleet console');
  const rows = page.locator('section[aria-labelledby=audit] tbody tr');
  await expect(rows.first()).toHaveText(/audit-eli\s*server\.add\s*audit-gpu-1\s*owner operator; runs nothing$/);
  await expect(page.getByRole('row', { name: /operator\.add\s+audit-eli/ })).toContainText('owner');
  // What was shown once is in no entry.
  await expect(page.locator('section[aria-labelledby=audit]')).not.toContainText(credential);
  await expect(page.locator('section[aria-labelledby=audit]')).not.toContainText(token);

  // A change made since shows on Refresh, at the top.
  const retired = await request.post(`${CONTROL_URL}/v1/servers/audit-gpu-1/retire`, { headers: { Authorization: `Bearer ${token}` } });
  expect(retired.ok(), await retired.text()).toBe(true);
  await page.getByRole('button', { name: 'Refresh' }).click();
  await expect(rows.first()).toHaveText(/audit-eli\s*server\.retire\s*audit-gpu-1/);
});
