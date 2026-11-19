import { API_TOKEN } from './stack.ts';
import { deployment, expect, operator, relayHas, reportTests, signIn, test } from './console.ts';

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
  const credential = await page.locator('code.secret').textContent();
  await expect(page.locator('code.command')).toHaveText(
    new RegExp(`^docker run .* -e FLEET_SERVER_ID=servers-gpu-1 -e FLEET_CREDENTIAL=${credential ?? ''} .* registry\\.livepeer\\.tools/livepeer-open-pool/fleet-agent:v0\\.1\\.0$`),
  );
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

test('changes what a server runs, and says why when fleet control refuses', async ({ page, request }) => {
  await operator(request, 'PUT', '/v1/deployments/move-chat', deployment('move-chat'));
  await operator(request, 'PUT', '/v1/deployments/move-image', deployment('move-image'));
  await operator(request, 'POST', '/v1/servers', { id: 'move-gpu-1', owner_id: 'operator', deployments: ['move-chat'] });
  await signIn(page);

  const row = page.getByRole('row', { name: /move-gpu-1/ });
  const runs = row.getByRole('textbox', { name: 'What move-gpu-1 runs' });
  await expect(runs).toHaveValue('move-chat');
  await runs.fill('move-chat, no-such-app');
  await row.getByRole('button', { name: 'Change what it runs' }).click();
  await expect(row.getByRole('alert')).toContainText('no such deployment: no-such-app');

  await runs.fill('move-image');
  await row.getByRole('button', { name: 'Change what it runs' }).click();
  await expect(row.getByRole('alert')).toHaveCount(0);
  // What it no longer runs leaves, finishing its sessions; what it runs now starts on probation.
  await expect(row.locator('.instances li')).toHaveText([/^move-chat\s+out, held, leaving\s*$/, /^move-image\s+probation\s+Hold in\s+Hold out\s+Cap$/]);
  await page.reload();
  await expect(page.getByRole('row', { name: /move-gpu-1/ }).getByRole('textbox', { name: 'What move-gpu-1 runs' })).toHaveValue('move-image');
});

test('caps the sessions an instance takes, and gives it its deployment’s again', async ({ page, request }) => {
  await operator(request, 'PUT', '/v1/deployments/cap-chat', deployment('cap-chat'));
  await operator(request, 'POST', '/v1/servers', { id: 'cap-gpu-1', owner_id: 'operator', deployments: ['cap-chat'] });
  await signIn(page);

  const row = () => page.getByRole('row', { name: /cap-gpu-1/ });
  const cap = () => row().getByRole('spinbutton', { name: 'Sessions cap-gpu-1’s cap-chat takes' });
  await expect(cap()).toHaveValue('');
  await cap().fill('2');
  await row().getByRole('button', { name: 'Cap', exact: true }).click();
  await expect(row()).toContainText('takes 2');
  await page.reload();
  await expect(cap()).toHaveValue('2');

  await cap().fill('');
  await row().getByRole('button', { name: 'Cap', exact: true }).click();
  await expect(row()).not.toContainText('takes 2');
  await expect(cap()).toHaveValue('');
});

test('shows what a relay’s tests of a server found, newest first, and says when there are none', async ({ page, request }) => {
  await operator(request, 'PUT', '/v1/deployments/tests-chat', deployment('tests-chat'));
  for (const id of ['tests-gpu-1', 'tests-gpu-2']) {
    await operator(request, 'POST', '/v1/servers', { id, owner_id: 'operator', deployments: ['tests-chat'] });
  }
  const now = Date.now();
  const at = (secondsAgo: number) => new Date(now - secondsAgo * 1000).toISOString().replace(/\.\d+Z$/, 'Z');
  const result = (n: string, secondsAgo: number, ok: boolean, detail: string) => ({
    id: n.repeat(32), server_id: 'tests-gpu-1', deployment_id: 'tests-chat', at: at(secondsAgo), ok, latency_ms: ok ? 41 : 5000, detail,
  });
  await reportTests(request, [result('a', 60, true, ''), result('b', 30, false, 'status 503, want 200')]);
  await signIn(page);

  await page.getByRole('row', { name: /tests-gpu-1/ }).getByRole('button', { name: 'Tests' }).click();
  const tests = page.getByRole('region', { name: 'Tests of tests-gpu-1' });
  await expect(tests.locator('tbody tr')).toHaveText([
    /tests-chat\s*failed\s*5000 ms\s*status 503, want 200$/,
    /tests-chat\s*passed\s*41 ms$/,
  ]);
  await expect(tests.locator('time').first()).toHaveAttribute('datetime', at(30));

  // A test reported since shows when the page is refreshed.
  await reportTests(request, [result('c', 0, true, '')]);
  await page.getByRole('button', { name: 'Refresh' }).click();
  await expect(tests.locator('tbody tr')).toHaveCount(3);

  await page.getByRole('row', { name: /tests-gpu-2/ }).getByRole('button', { name: 'Tests' }).click();
  await expect(page.getByRole('region', { name: 'Tests of tests-gpu-2' })).toContainText('No relay has tested tests-gpu-2 in the last two weeks.');
  await page.getByRole('button', { name: 'Close' }).click();
  await expect(page.getByRole('region', { name: /Tests of/ })).toHaveCount(0);
});

test('shows the image each server’s agent runs, and which are behind the one fleet control wants', async ({ page, request }) => {
  await operator(request, 'PUT', '/v1/deployments/agents-chat', deployment('agents-chat'));
  for (const id of ['agents-gpu-1', 'agents-gpu-2', 'agents-gpu-3']) {
    await operator(request, 'POST', '/v1/servers', { id, owner_id: 'operator', deployments: ['agents-chat'] });
  }
  // Fleet control moves an agent that is behind, a pass every five seconds,
  // and the server then shows as on its way. An instance the operator holds
  // keeps its server's agent where it is, so what shows here does not depend
  // on when a pass runs.
  await operator(request, 'PUT', '/v1/servers/agents-gpu-1/instances/agents-chat/hold', { rotation: 'out', reason: 'kept for this test' });
  // The tests' fleet control wants v0.1.0.
  await relayHas(request, 'agents-gpu-1', 'agents-chat', 0, 'registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.0.9');
  await signIn(page);
  await expect(page.getByRole('row', { name: /agents-gpu-1/ }).locator('.agent')).toHaveText('v0.0.9, behind v0.1.0');
  await expect(page.getByRole('row', { name: /agents-gpu-2/ }).locator('.agent')).toHaveText('not connected');

  await relayHas(request, 'agents-gpu-1', 'agents-chat', 0, 'registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0');
  await page.getByRole('button', { name: 'Refresh' }).click();
  await expect(page.getByRole('row', { name: /agents-gpu-1/ }).locator('.agent')).toHaveText('v0.1.0');
});
