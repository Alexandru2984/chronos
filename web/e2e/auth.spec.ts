import { expect, test } from '@playwright/test';
import { registerViaUi, loginViaUi, uniqueId } from './helpers';

test.describe('authentication', () => {
  test('register creates an account and lands on the dashboard', async ({ page }) => {
    const { username } = await registerViaUi(page);
    expect(username.length).toBeGreaterThan(3);
    await expect(page.getByRole('heading', { name: 'Universes' })).toBeVisible();
  });

  test('logout then login restores the session', async ({ page, context }) => {
    const { username } = await registerViaUi(page);
    await page.getByRole('button', { name: 'Log out' }).click();
    await expect(page).toHaveURL(/\/login$/);
    await context.clearCookies();
    await loginViaUi(page, username);
    await expect(page.getByRole('heading', { name: 'Universes' })).toBeVisible();
  });

  test('duplicate registration is rejected', async ({ page }) => {
    const { email } = await registerViaUi(page);
    await page.getByRole('button', { name: 'Log out' }).click();
    await page.goto('/register');
    await page.getByLabel('Email').fill(email);
    await page.getByLabel('Username').fill(`other_${uniqueId()}`.slice(0, 32));
    await page.getByLabel('Password').fill('supersecret123');
    await page.getByRole('button', { name: 'Create account' }).click();
    await expect(page.getByRole('alert')).toContainText(/already registered/i);
  });
});
