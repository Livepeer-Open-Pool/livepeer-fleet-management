import { API_TOKEN } from './stack.ts';
import { expect, signIn, test } from './console.ts';

test('the owner gives an operator a token of their own, who signs in with it, and takes it back', async ({ page }) => {
  await signIn(page, '/operators');
  await expect(page).toHaveTitle('Operators · Fleet console');
  await expect(page.locator('header .me')).toHaveText('Signed in as owner');

  await page.getByLabel('Name').fill('e2e-alice');
  await page.getByRole('button', { name: 'Add operator' }).click();
  await expect(page.getByRole('heading', { name: 'The token of e2e-alice' })).toBeVisible();
  await expect(page.locator('code.secret')).toHaveText(/^[0-9a-f]{64}$/);
  const token = (await page.locator('code.secret').textContent()) ?? '';
  await page.getByRole('button', { name: 'Done' }).click();
  await expect(page.locator('code.secret')).toHaveCount(0);
  await expect(page.getByRole('row', { name: /e2e-alice/ })).toBeVisible();

  // A name twice is refused, in fleet control's words.
  await page.getByLabel('Name').fill('e2e-alice');
  await page.getByRole('button', { name: 'Add operator' }).click();
  await expect(page.locator('section[aria-labelledby=add-operator] [role=alert]')).toHaveText('an operator already has this name');

  // She signs in with it: the console says who she is, and she sees the fleet, and no way to change operators.
  await page.getByRole('button', { name: 'Sign out' }).click();
  await page.getByLabel('API token').fill(token);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.locator('header .me')).toHaveText('Signed in as e2e-alice');
  await expect(page.getByText('Only the owner adds and removes operators.')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Add operator' })).toHaveCount(0);
  await expect(page.getByRole('row', { name: /e2e-alice/ }).getByRole('button', { name: 'Remove' })).toHaveCount(0);
  await page.getByRole('link', { name: 'Servers' }).click();
  await expect(page.getByRole('heading', { name: 'Servers', exact: true })).toBeVisible();
  await page.reload();
  await expect(page.locator('header .me')).toHaveText('Signed in as e2e-alice');

  // The owner takes it back, asked first; her token then opens nothing.
  await page.getByRole('button', { name: 'Sign out' }).click();
  await page.getByLabel('API token').fill(API_TOKEN);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await page.getByRole('link', { name: 'Operators' }).click();
  await page.getByRole('row', { name: /e2e-alice/ }).getByRole('button', { name: 'Remove' }).click();
  await page.getByRole('button', { name: 'Keep them' }).click();
  await expect(page.getByRole('row', { name: /e2e-alice/ })).toBeVisible();
  await page.getByRole('row', { name: /e2e-alice/ }).getByRole('button', { name: 'Remove' }).click();
  await page.getByRole('button', { name: 'Remove e2e-alice' }).click();
  await expect(page.getByRole('status')).toHaveText('Removed e2e-alice: their token no longer works.');
  await expect(page.getByRole('row', { name: /e2e-alice/ })).toHaveCount(0);

  await page.getByRole('button', { name: 'Sign out' }).click();
  await page.getByLabel('API token').fill(token);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('alert')).toHaveText('Fleet control does not know this token.');
});
