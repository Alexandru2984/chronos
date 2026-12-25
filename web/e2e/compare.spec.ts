import { expect, test } from '@playwright/test';
import { createUniverseViaUi, registerViaUi } from './helpers';

test.describe('timeline comparison', () => {
  test('compare two diverged timelines and render differences', async ({ page }) => {
    await registerViaUi(page);
    await createUniverseViaUi(page, 'Comparison Universe');
    await page.getByRole('tab', { name: 'Timelines' }).click();

    await page.locator('#sim-ticks').fill('3');
    await page.getByRole('button', { name: 'Run simulation' }).click();
    await expect(page.getByText('tick 3/3')).toBeVisible({ timeout: 20_000 });
    await expect(page.locator('tr', { hasText: 'Root' }).first()).toContainText('3');

    await page.getByRole('button', { name: 'Fork', exact: true }).first().click();
    await page.getByLabel('Fork tick').fill('2');
    await page.getByLabel('Fork name').fill('Variant');
    await page.getByRole('button', { name: 'Create branch' }).click();
    await expect(page.getByText('Variant').first()).toBeVisible();
    await page.locator('#sim-ticks').fill('1');
    await page.getByRole('button', { name: 'Run simulation' }).click();
    await expect(page.getByText('tick 3/3')).toBeVisible({ timeout: 20_000 });

    await page.getByRole('tab', { name: 'Compare' }).click();
    await expect(page.getByRole('button', { name: 'Compare' })).toBeVisible();
    await page.getByRole('button', { name: 'Compare' }).click();
    await expect(page.getByRole('heading', { name: 'Side-by-side state' })).toBeVisible({ timeout: 20_000 });
    await expect(page.getByText(/identical over the comparable window|first divergent tick/)).toBeVisible();
    await expect(page.getByLabel('Comparison tick')).toBeVisible();
  });
});
