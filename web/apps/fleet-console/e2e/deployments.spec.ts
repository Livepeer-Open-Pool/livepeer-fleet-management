import { expect, signIn, test } from './console.ts';

const digest = `sha256:${'b'.repeat(64)}`;

test('creates a deployment, changes its price and keeps it, writes its test, and deletes it', async ({ page }) => {
  await signIn(page, '/deployments');
  await expect(page).toHaveTitle('Deployments · Fleet console');

  await page.getByRole('button', { name: 'New deployment' }).click();
  await page.getByLabel('Name', { exact: true }).fill('deploy-chat');
  await page.getByLabel('Capability').fill('llm');
  await page.getByLabel('Image, pinned by digest').fill('registry.example.com/chat:latest');
  await page.getByLabel(/Price, in US dollars/).fill('0.002');
  await page.getByLabel('Command').fill('--model\nsmall');
  await page.getByLabel('Environment').fill('LOG=debug');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('.editor > [role=alert]')).toContainText('does not match');

  await page.getByLabel('Image, pinned by digest').fill(`registry.example.com/chat@${digest}`);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('status')).toHaveText('Saved deploy-chat.');
  await expect(page.getByRole('row', { name: /deploy-chat/ })).toContainText('$0.002 per request');

  await page.getByRole('row', { name: /deploy-chat/ }).getByRole('button', { name: 'Edit' }).click();
  await page.getByLabel('Serves').selectOption('persistent');
  await expect(page.getByLabel(/Price, in US dollars/)).toHaveAccessibleName('Price, in US dollars per hour');
  await page.getByLabel(/Price, in US dollars/).fill('1.5');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('status')).toHaveText('Saved deploy-chat.');
  await page.reload();
  await expect(page.getByRole('row', { name: /deploy-chat/ })).toContainText('$1.5 per hour');

  await page.getByRole('row', { name: /deploy-chat/ }).getByRole('button', { name: 'Edit' }).click();
  await expect(page.getByLabel('Command')).toHaveValue('--model\nsmall');
  const test = page.getByLabel('Test, as JSON');
  await expect(page.getByText('It has none yet')).toBeVisible();
  await test.fill('{ "method": ');
  await page.getByRole('button', { name: 'Save test' }).click();
  await expect(page.locator('section[aria-labelledby=test] [role=alert]')).toContainText('The test is not JSON');
  const example = { method: 'GET', path: '/health', headers: [], body_kind: 'none', body: '', parts: [], expect_status: 200, expect_content_type: '',
    expect_contains: [], expect_json: [], expect_min_bytes: 0, expect_stream: { min_events: 0, last_contains: '' } };
  await test.fill(JSON.stringify({ ...example, timeout_ms: 0 }));
  await page.getByRole('button', { name: 'Save test' }).click();
  await expect(page.locator('section[aria-labelledby=test] [role=alert]')).toContainText('timeout_ms');
  await test.fill(JSON.stringify({ ...example, timeout_ms: 5000 }));
  await page.getByRole('button', { name: 'Save test' }).click();
  await expect(page.getByRole('status')).toHaveText('Saved the test of deploy-chat.');
  await expect(page.getByRole('button', { name: 'Remove test' })).toBeVisible();

  await page.getByRole('button', { name: 'Delete…' }).click();
  await page.getByRole('button', { name: 'Delete deploy-chat' }).click();
  await expect(page.getByRole('status')).toHaveText('Deleted deploy-chat.');
  await expect(page.getByRole('row', { name: /deploy-chat/ })).toHaveCount(0);
});

test('moves between pages without loading the page again, and back', async ({ page }) => {
  await signIn(page, '/deployments');
  await page.evaluate(() => {
    (window as unknown as { same: boolean }).same = true;
  });
  await page.getByRole('link', { name: 'Servers' }).click();
  await expect(page.getByRole('heading', { name: 'Servers' })).toBeVisible();
  await expect(page).toHaveURL('/');
  await expect(page).toHaveTitle('Servers · Fleet console');
  expect(await page.evaluate(() => (window as unknown as { same?: boolean }).same)).toBe(true);
  await page.goBack();
  await expect(page.getByRole('heading', { name: 'Deployments' })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Deployments' })).toHaveAttribute('aria-current', 'page');

  await page.goto('/nowhere');
  await expect(page.getByText('The console has no page at this address.')).toBeVisible();
  await expect(page).toHaveTitle('No such page · Fleet console');
});
