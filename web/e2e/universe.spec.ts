import { expect, test } from '@playwright/test';
import { createUniverseViaUi, registerViaUi } from './helpers';

test.describe('universe management', () => {
  test('create a universe through the wizard', async ({ page }) => {
    await registerViaUi(page);
    const url = await createUniverseViaUi(page, 'Wizard Universe');
    await expect(page.getByRole('heading', { name: 'Wizard Universe' })).toBeVisible();
    expect(url).toMatch(/\/universes\/[0-9a-f-]{36}$/);
  });

  test('add a faction through the faction editor', async ({ page }) => {
    await registerViaUi(page);
    await createUniverseViaUi(page, 'Faction Universe');
    await page.getByRole('tab', { name: 'Factions' }).click();
    await page.getByRole('button', { name: '+ Add faction' }).click();
    await page.getByLabel('Faction identifier').last().fill('beta');
    await page.getByLabel('Faction name').last().fill('Beta Collective');
    await page.getByLabel('Faction Population').last().fill('250');
    await page.getByLabel('Faction Food').last().fill('120');
    await page.getByRole('button', { name: 'Save entities' }).click();
    await expect(page.getByText('Factions and relationships saved.')).toBeVisible();
  });

  test('archive and restore a universe', async ({ page }) => {
    await registerViaUi(page);
    await createUniverseViaUi(page, 'Lifecycle Universe');
    await page.getByRole('tab', { name: 'Settings' }).click();
    await page.getByRole('button', { name: 'Archive' }).click();
    await expect(page.getByText('Universe archived.')).toBeVisible();
    await page.getByRole('button', { name: 'Restore' }).click();
    await expect(page.getByText('Universe restored.')).toBeVisible();
  });
});
