import { expect, test } from '@playwright/test';
import { createUniverseViaUi, registerViaUi } from './helpers';

test.describe('simulation execution', () => {
  test('run a three-tick simulation and inspect the committed state', async ({ page }) => {
    await registerViaUi(page);
    await createUniverseViaUi(page, 'Simulation Universe');
    await page.getByRole('tab', { name: 'Timelines' }).click();
    await page.locator('#sim-ticks').fill('3');
    await page.getByRole('button', { name: 'Run simulation' }).click();
    await expect(page.getByText('tick 3/3')).toBeVisible({ timeout: 20_000 });

    // The inspector reloads with the new head tick and verifies the hash.
    await expect(page.getByText('Historical inspector')).toBeVisible();
    await expect(page.getByText('hash verified')).toBeVisible();
    await expect(page.getByText('SHA-256')).toBeVisible();
  });

  test('recent jobs record completion', async ({ page }) => {
    await registerViaUi(page);
    await createUniverseViaUi(page, 'Job Universe');
    await page.getByRole('tab', { name: 'Timelines' }).click();
    await page.locator('#sim-ticks').fill('1');
    await page.getByRole('button', { name: 'Run simulation' }).click();
    await expect(page.getByText('tick 1/1')).toBeVisible({ timeout: 20_000 });
    await expect(page.getByText('completed').first()).toBeVisible();
  });
});
