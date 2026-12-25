import { expect, test } from '@playwright/test';
import { createUniverseViaUi, registerViaUi } from './helpers';

test.describe('timeline branching', () => {
  test('fork from a historical tick and evolve the branch independently', async ({ page }) => {
    await registerViaUi(page);
    await createUniverseViaUi(page, 'Branching Universe');
    await page.getByRole('tab', { name: 'Timelines' }).click();

    await page.locator('#sim-ticks').fill('3');
    await page.getByRole('button', { name: 'Run simulation' }).click();
    await expect(page.getByText('tick 3/3')).toBeVisible({ timeout: 20_000 });
    const parentRow = page.locator('tr', { hasText: 'Root' });
    await expect(parentRow.first()).toContainText('3');

    await page.getByRole('button', { name: 'Fork', exact: true }).first().click();
    await page.getByLabel('Fork tick').fill('2');
    await page.getByLabel('Fork name').fill('Cooperative Branch');
    await page.getByRole('button', { name: 'Create branch' }).click();
    await expect(page.getByText('Cooperative Branch').first()).toBeVisible();

    // The new branch is selected automatically; advance only it.
    await expect(page.getByText('Cooperative Branch').first()).toBeVisible();
    await page.locator('#sim-ticks').fill('1');
    await page.getByRole('button', { name: 'Run simulation' }).click();
    await expect(page.getByText('tick 3/3')).toBeVisible({ timeout: 20_000 });

    // Parent history must remain untouched at tick 3.
    const rootRow = page.locator('tr', { hasText: 'Root' });
    await expect(rootRow.first()).toContainText('3');
  });
});
