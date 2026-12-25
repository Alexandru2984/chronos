import { expect, test } from '@playwright/test';
import { createExampleUniverse, PASSWORD, register, simulate } from './helpers';

test('edit a universe, its timeline laws and events', async ({ page }) => {
  await register(page);
  await createExampleUniverse(page, 'Editable World');
  const universeUrl = new URL(page.url()).pathname;

  await page.getByRole('link', { name: 'Edit universe' }).click();
  await page.getByRole('tab', { name: 'General' }).click();
  await page.getByLabel('Universe name').fill('Renamed World');
  await page.getByRole('button', { name: 'Save changes' }).click();
  await expect(page.getByText('Saved.')).toBeVisible();
  await page.goto(universeUrl);
  await expect(page.getByRole('heading', { name: 'Renamed World', level: 1 })).toBeVisible();

  // Laws can be edited before the timeline advances.
  await page.getByRole('table').getByRole('link').first().click();
  await page.getByRole('tab', { name: 'Laws' }).click();
  await page.getByLabel('Seed').fill('42');
  await page.getByRole('button', { name: 'Save laws' }).click();
  await expect(page.getByText('Saved.')).toBeVisible();

  await page.getByRole('tab', { name: 'Events' }).click();
  await page.getByRole('button', { name: 'Add event' }).click();
  const form = page.getByRole('form', { name: 'New event' });
  await form.getByLabel('Event name').fill('Meteor shower');
  await form.getByRole('button', { name: 'Save event' }).click();
  const meteor = page.getByRole('listitem').filter({ hasText: 'Meteor shower' });
  await expect(meteor).toContainText('pending');
  await page.getByRole('button', { name: 'Cancel Meteor shower' }).click();
  // Never having been active, it is removed.
  await expect(meteor).toHaveCount(0);

  await simulate(page, 3);
  await page.getByRole('tab', { name: 'Laws' }).click();
  await expect(page.getByText('Laws are fixed once a timeline has advanced')).toBeVisible();

  await page.getByRole('button', { name: 'Rename' }).click();
  await page.getByRole('dialog').getByLabel('Timeline name').fill('Main line');
  await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('heading', { name: 'Main line', level: 1 })).toBeVisible();

  await page.getByRole('button', { name: 'Branch', exact: true }).click();
  await page.getByRole('dialog').getByLabel('Branch name').fill('Short lived');
  await page.getByRole('dialog').getByRole('button', { name: 'Create branch' }).click();
  await expect(page.getByRole('heading', { name: 'Short lived', level: 1 })).toBeVisible();
  await page.getByRole('button', { name: 'Archive' }).click();
  await expect(page.getByRole('button', { name: 'Run simulation' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Unarchive' }).click();
  await expect(page.getByRole('button', { name: 'Run simulation' })).toBeVisible();
  await page.getByRole('button', { name: 'Delete', exact: true }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete timeline' }).click();
  await expect(page.getByRole('heading', { name: 'Renamed World', level: 1 })).toBeVisible();
  await expect(page.getByRole('table').getByRole('link')).toHaveCount(1);
});

test('manage universes and account settings', async ({ page }) => {
  const email = await register(page);
  await createExampleUniverse(page, 'Keeper');
  await page.goto('/');

  await page.getByRole('button', { name: 'Duplicate Keeper' }).click();
  await expect(page.getByRole('link', { name: 'Keeper (copy)' })).toBeVisible();
  await page.getByRole('button', { name: 'Archive Keeper (copy)' }).click();
  await expect(page.getByRole('link', { name: 'Keeper (copy)' })).toHaveCount(0);
  await page.getByRole('tab', { name: 'Archived' }).click();
  await page.getByRole('button', { name: 'Restore Keeper (copy)' }).click();
  await page.getByRole('tab', { name: 'Active' }).click();
  await page.getByRole('button', { name: 'Delete Keeper (copy)' }).click();
  const confirm = page.getByRole('dialog');
  await expect(confirm.getByRole('button', { name: 'Delete permanently' })).toBeDisabled();
  await confirm.getByRole('textbox').fill('Keeper (copy)');
  await confirm.getByRole('button', { name: 'Delete permanently' }).click();
  await expect(page.getByRole('link', { name: 'Keeper (copy)' })).toHaveCount(0);
  await expect(page.getByRole('link', { name: 'Keeper', exact: true })).toBeVisible();

  await page.getByRole('link', { name: 'Settings' }).click();
  await page.getByLabel('Display name').fill('Cartographer');
  await page.getByRole('button', { name: 'Save profile' }).click();
  await expect(page.getByText('Profile saved.')).toBeVisible();
  await page.getByLabel('Theme', { exact: true }).selectOption('dark');
  await expect(page.locator('html')).toHaveClass(/dark/);
  const next = `${PASSWORD}-changed`;
  await page.getByLabel('Current password').fill(PASSWORD);
  await page.getByLabel('New password').fill(next);
  await page.getByRole('button', { name: 'Change password' }).click();
  await expect(page.getByText('Password changed.')).toBeVisible();

  await page.getByRole('button', { name: 'Sign out' }).click();
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill(next);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByText('Cartographer')).toBeVisible();
});
