import { readFile } from 'node:fs/promises';
import { deliverUsage, expect, signIn, test } from './console.ts';

test('shows what a relay delivered, by deployment and by server, each day and hour, and exports it', async ({ page, request }) => {
  // Six requests in the minute that just ended, as a relay meters them.
  const end = new Date(Math.floor(Date.now() / 60_000) * 60_000);
  const start = new Date(end.getTime() - 60_000);
  await deliverUsage(request, [
    {
      record_id: `relay-e2e:usage-gpu:usage-echo:${start.toISOString()}:0.001`, kind: 'requests', relay_id: 'relay-e2e',
      server_id: 'usage-gpu', deployment_id: 'usage-echo', owner_id: 'operator', session_id: '',
      started_at: start.toISOString(), ended_at: end.toISOString(), duration_ms: 0, requests: 6,
      price_usd: '0.001', price_unit: 'request', value_usd: '0.006',
    },
  ]);
  const day = end.toISOString().slice(0, 10);
  const hour = `${day} ${end.toISOString().slice(11, 13)}:00`;

  await signIn(page);
  await page.getByRole('link', { name: 'Usage' }).click();
  await expect(page.getByLabel('To')).toHaveValue(new Date().toISOString().slice(0, 10));
  const totals = page.getByRole('table', { name: 'Over the range' });
  await expect(totals.getByRole('row', { name: /usage-echo/ })).toContainText('0.006');
  await expect(totals.getByRole('row', { name: /usage-echo/ })).toContainText('6');
  await expect(page.getByRole('table', { name: 'By day' }).getByRole('row', { name: /usage-echo/ })).toContainText(day);

  await page.getByLabel('By').selectOption('server');
  await page.getByLabel('Each').selectOption('hour');
  const byHour = page.getByRole('table', { name: 'By hour' }).getByRole('row', { name: /usage-gpu/ });
  await expect(byHour).toContainText(hour);
  await expect(byHour).toContainText('0.006');

  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('link', { name: 'Download these rows as CSV' }).click(),
  ]);
  expect(download.suggestedFilename()).toMatch(/^usage-by-server-by-hour-\d{4}-\d{2}-\d{2}-to-\d{4}-\d{2}-\d{2}\.csv$/);
  expect(await readFile(await download.path(), 'utf8')).toContain(`,usage-gpu,0.006,0,0,6\r\n`);

  await page.getByLabel('From').fill('2000-01-01');
  await expect(page.getByRole('alert')).toContainText('a summary by hour reaches at most 31 days');
  await page.getByLabel('From').fill('2999-01-01');
  await expect(page.getByRole('alert')).toHaveText('The range ends before it starts.');
});
