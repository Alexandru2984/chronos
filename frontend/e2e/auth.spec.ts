import { expect, test } from '@playwright/test';
import { createExampleUniverse, PASSWORD, register } from './helpers';

test('registration, sign-out and sign-in', async ({ page }) => {
  const email = await register(page);

  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(page.getByRole('heading', { name: 'Sign in to Chronos' })).toBeVisible();

  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill('not the password at all');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('alert')).toContainText('incorrect');

  await page.getByLabel('Password').fill(PASSWORD);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('heading', { name: 'Universes' })).toBeVisible();

  // The session survives a reload.
  await page.reload();
  await expect(page.getByRole('heading', { name: 'Universes' })).toBeVisible();
});

test('accounts are isolated and sharing is read-only', async ({ browser }) => {
  const owner = await (await browser.newContext()).newPage();
  const guest = await (await browser.newContext()).newPage();
  await register(owner, 'Owner');
  const guestEmail = await register(guest, 'Guest');
  await createExampleUniverse(owner, 'Private World');
  const url = new URL(owner.url()).pathname;

  await guest.goto(url);
  await expect(guest.getByRole('alert')).toContainText('not found');

  await owner.getByRole('button', { name: 'Share' }).click();
  await owner.getByLabel('Email of a registered user').fill(guestEmail);
  await owner.getByRole('dialog').getByRole('button', { name: 'Share' }).click();
  await expect(owner.getByRole('dialog').getByText(guestEmail)).toBeVisible();

  await guest.reload();
  await expect(guest.getByRole('heading', { name: 'Private World' })).toBeVisible();
  await expect(guest.getByText('Shared by Owner · read only')).toBeVisible();
  await expect(guest.getByRole('button', { name: 'Delete' })).toHaveCount(0);
  await guest.getByRole('table').getByRole('link').first().click();
  await expect(guest.getByRole('region', { name: 'Simulation control' })).toBeVisible();
  await expect(guest.getByRole('button', { name: 'Run simulation' })).toHaveCount(0);
});
