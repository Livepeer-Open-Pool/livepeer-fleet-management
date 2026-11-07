// Named to run last: it stops a region's pool, and the site has to show what
// the other says. It puts the region back when it is done.
import { expect, region, test } from './public.ts';

test('shows what the region that is up says, and names the one that is down', async ({ page }) => {
  await region('eu-west', 'stop');
  try {
    await page.goto('/');
    const facts = page.getByRole('table', { name: 'The pool’s regions' });
    await expect(facts.getByRole('row', { name: /US East/ })).toContainText('15%');
    await expect(facts.getByRole('row', { name: /EU West/ })).toHaveCount(0);
    await expect(page.getByRole('status').filter({ hasText: 'Not every region answered' })).toContainText('EU West: EU West did not answer.');
    await expect(page.getByRole('list', { name: 'The pool’s regions' }).getByRole('listitem')).toHaveText([/US East\s+up/, /EU West\s+not answering/]);

    await page.goto('/leaderboard/');
    const alice = page.getByRole('table', { name: 'Members by what they earned' }).getByRole('row', { name: /Alice/ });
    await expect(alice).toContainText('0.0425 ETH');
    await expect(alice).toContainText('US East');
    await expect(alice).not.toContainText('EU West');
  } finally {
    await region('eu-west', 'start');
  }
});
