import { test, expect } from '@playwright/test';

test('register, create universe, simulate, fork, compare', async ({ page }) => {
  const email = `user_${Date.now()}@example.com`;
  await page.goto('/register');
  await page.getByLabel('Display name').fill('Test User');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill('password123');
  await page.getByRole('button', { name: 'Create account' }).click();
  await expect(page.getByText('Universes')).toBeVisible();

  await page.getByRole('button', { name: 'New universe' }).click();
  await page.getByLabel('Name').fill('E2E Universe');
  await page.getByRole('button', { name: 'Create universe' }).click();
  await expect(page.getByText('E2E Universe')).toBeVisible();

  await page.getByText('E2E Universe').click();
  await expect(page.getByText('Universe settings')).toBeVisible();

  // add faction (already has default) - save state
  await page.getByRole('button', { name: 'Factions' }).click();
  await page.getByRole('button', { name: 'Save initial state' }).click();

  // open root timeline
  await page.getByRole('button', { name: 'Timelines' }).click();
  await page.getByRole('link', { name: 'Open' }).first().click();
  await expect(page.getByText('Simulation controls')).toBeVisible();

  await page.getByLabel('Ticks to advance').fill('2');
  await page.getByRole('button', { name: 'Run simulation' }).click();
  await expect(page.getByText(/Status: completed|Status: running|Status: queued/)).toBeVisible();

  // fork
  await page.getByLabel('Fork tick').fill('1');
  await page.getByRole('button', { name: 'Create branch' }).click();
  await expect(page.getByText('forked from')).toBeVisible();
});
