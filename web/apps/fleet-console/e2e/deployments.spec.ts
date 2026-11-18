import { deployment, expect, operator, relayHas, reportTests, signIn, test } from './console.ts';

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

test('shows a rollout moving an instance to a new spec: finishing its session, waiting for its test, done', async ({ page, request }) => {
  test.slow(); // fleet control moves a rollout on every 5 s, and the page asks every 5 s
  await operator(request, 'PUT', '/v1/deployments/roll-chat', deployment('roll-chat'));
  await operator(request, 'POST', '/v1/servers', { id: 'roll-gpu-1', owner_id: 'operator', deployments: ['roll-chat'] });
  let n = 0;
  const passes = () => reportTests(request, [{
    id: (n++).toString(16).padStart(32, '0'), server_id: 'roll-gpu-1', deployment_id: 'roll-chat',
    at: new Date().toISOString().replace(/\.\d+Z$/, 'Z'), ok: true, latency_ms: 40, detail: '',
  }]);
  await relayHas(request, 'roll-gpu-1', 'roll-chat', 1);
  await passes();
  await signIn(page, '/deployments');
  const rollout = page.getByRole('row', { name: /roll-chat/ }).locator('.rollout');
  await expect(rollout).toHaveText('1 of 1 done');

  // A new port is a new spec. The instance, with a session on it, stops taking more and finishes it.
  await page.getByRole('row', { name: /roll-chat/ }).getByRole('button', { name: 'Edit' }).click();
  await page.getByLabel('Port').fill('8001');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('status')).toHaveText('Saved roll-chat.');
  await expect(async () => {
    await relayHas(request, 'roll-gpu-1', 'roll-chat', 1);
    await expect(rollout).toHaveText(/^0 of 1 done\s*roll-gpu-1 finishing 1 session, for 0 min$/, { timeout: 1000 });
  }).toPass({ timeout: 30_000 });

  // Its session done, it is given the spec, and waits for its test.
  await expect(async () => {
    await relayHas(request, 'roll-gpu-1', 'roll-chat', 0);
    await expect(rollout).toHaveText(/roll-gpu-1 waiting for its test, for 0 min of 15$/, { timeout: 1000 });
  }).toPass({ timeout: 30_000 });

  // Its test passes: it is back in rotation, and the rollout is done.
  await expect(async () => {
    await relayHas(request, 'roll-gpu-1', 'roll-chat', 0);
    await passes();
    await expect(rollout).toHaveText('1 of 1 done', { timeout: 1000 });
  }).toPass({ timeout: 30_000 });
});
