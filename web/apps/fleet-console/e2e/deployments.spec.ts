import { deployment, expect, operator, signIn, test } from './console.ts';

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

test('uploads a file a test sends, and saves a test that uploads it', async ({ page, request }) => {
  await operator(request, 'PUT', '/v1/deployments/upload-whisper', deployment('upload-whisper'));
  await signIn(page, '/deployments');
  const files = page.locator('section[aria-labelledby=test-files]');
  await expect(files.getByRole('row', { name: /speech\.wav/ })).toContainText('sample:speech.wav');

  await files.getByLabel('A file to upload, at most 5 MB').setInputFiles({ name: 'clip.mp3', mimeType: 'audio/mpeg', buffer: Buffer.from('ID3 a clip') });
  await files.getByRole('button', { name: 'Upload', exact: true }).click();
  await expect(files.getByRole('status')).toContainText('Uploaded clip.mp3 as sha256:');
  const id = (await files.getByRole('row', { name: /clip\.mp3/ }).locator('code').textContent()) ?? '';
  expect(id).toMatch(/^sha256:[0-9a-f]{64}$/);
  await expect(files.getByRole('row', { name: /clip\.mp3/ })).toContainText('audio/mpeg');

  await page.getByRole('row', { name: /upload-whisper/ }).getByRole('button', { name: 'Edit' }).click();
  const translation = {
    method: 'POST', path: '/v1/audio/translations', headers: [], body_kind: 'form', body: '',
    parts: [{ name: 'file', value: '', file: id }, { name: 'model', value: 'whisper-1', file: '' }],
    expect_status: 200, expect_content_type: '', expect_contains: [], expect_json: [], expect_min_bytes: 0,
    expect_stream: { min_events: 0, last_contains: '' }, timeout_ms: 30000,
  };
  await page.getByLabel('Test, as JSON').fill(JSON.stringify(translation));
  await page.getByRole('button', { name: 'Save test' }).click();
  await expect(page.locator('section[aria-labelledby=test] [role=alert]')).toHaveCount(0);
  await expect(page.locator('p.notice')).toHaveText('Saved the test of upload-whisper.');
  await page.reload();
  await page.getByRole('row', { name: /upload-whisper/ }).getByRole('button', { name: 'Edit' }).click();
  await expect(page.getByLabel('Test, as JSON')).toHaveValue(new RegExp(`"file": "${id}"`));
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
