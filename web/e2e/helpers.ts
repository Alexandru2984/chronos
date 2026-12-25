import { expect, type Page } from '@playwright/test';

export function uniqueId(): string {
  return `${Date.now().toString(36)}${Math.floor(Math.random() * 1e6).toString(36)}`;
}

export async function registerViaUi(page: Page): Promise<{ email: string; username: string }> {
  const id = uniqueId();
  const email = `e2e_${id}@example.com`;
  const username = `e2e_${id}`.slice(0, 32);
  await page.goto('/register');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Username').fill(username);
  await page.getByLabel('Display name (optional)').fill('E2E Tester');
  await page.getByLabel('Password').fill('supersecret123');
  await page.getByRole('button', { name: 'Create account' }).click();
  await expect(page.getByRole('heading', { name: 'Universes' })).toBeVisible();
  return { email, username };
}

export async function loginViaUi(page: Page, loginId: string): Promise<void> {
  await page.goto('/login');
  await page.getByLabel('Email or username').fill(loginId);
  await page.getByLabel('Password').fill('supersecret123');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('heading', { name: 'Universes' })).toBeVisible();
}

export async function createUniverseViaUi(page: Page, name: string): Promise<string> {
  await page.getByRole('link', { name: 'New universe' }).click();
  await page.locator('#u-name').fill(name);
  await page.getByRole('button', { name: 'Next' }).click();
  await page.getByRole('button', { name: '+ Add faction' }).click();
  await page.getByLabel('Faction identifier').fill('alpha');
  await page.getByLabel('Faction name').fill('Alpha');
  await page.getByRole('button', { name: 'Next' }).click();
  await page.getByRole('button', { name: 'Next' }).click();
  await page.getByRole('button', { name: 'Create universe' }).click();
  await expect(page).toHaveURL(/\/universes\/[0-9a-f-]+$/);
  return page.url();
}
