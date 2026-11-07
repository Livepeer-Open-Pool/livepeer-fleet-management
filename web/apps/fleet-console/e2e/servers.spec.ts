import { API_TOKEN } from './stack.ts';
import { deployment, expect, operator, test } from './console.ts';

test('signs in, adds a server and shows its credential once, holds an instance, and signs out', async ({ page, request }) => {
  await operator(request, 'PUT', '/v1/deployments/servers-chat', deployment('servers-chat'));

  await page.goto('/');
  await page.getByLabel('API token').fill('not-the-token');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('alert')).toHaveText('Fleet control does not know this token.');
  await page.getByLabel('API token').fill(API_TOKEN);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('heading', { name: 'Servers' })).toBeVisible();

  await page.getByLabel('Name').fill('servers-gpu-1');
  await page.getByLabel('Deployments').fill('servers-chat');
  await page.getByRole('button', { name: 'Add server' }).click();
  await expect(page.getByRole('heading', { name: 'The credential of servers-gpu-1' })).toBeVisible();
  await expect(page.locator('code.secret')).toHaveText(/^[0-9a-f]{64}$/);
  await page.getByRole('button', { name: 'Done' }).click();
  await expect(page.locator('code.secret')).toHaveCount(0);

  const row = page.getByRole('row', { name: /servers-gpu-1/ });
  await expect(row).toContainText('probation');
  await row.getByRole('button', { name: 'Hold in' }).click();
  await expect(row).toContainText('in, held');
  await row.getByRole('button', { name: 'Release' }).click();
  await expect(row.getByRole('button', { name: 'Hold in' })).toBeVisible();

  await page.reload();
  await expect(page.getByRole('row', { name: /servers-gpu-1/ })).toBeVisible();
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
});
