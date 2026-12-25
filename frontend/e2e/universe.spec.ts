import { expect, test } from '@playwright/test';
import { createExampleUniverse, register, simulate } from './helpers';

test('create a universe and a faction, then reproduce the reference scenario', async ({ page }) => {
  await register(page);
  await page.getByRole('link', { name: 'New universe' }).click();
  await page.getByLabel('Universe name').fill('Reference World');
  await page.getByRole('button', { name: 'Continue' }).click();

  // The defaults of a new faction are the reference scenario.
  await page.getByLabel('New faction name').fill('Alpha');
  await page.getByRole('button', { name: 'Add faction' }).click();
  await page.getByLabel('Population').fill('100');
  await page.getByLabel('Food', { exact: true }).first().fill('100');
  await page.getByLabel('Energy', { exact: true }).first().fill('100');
  await page.getByLabel('Materials', { exact: true }).first().fill('100');
  await page.getByLabel('Technology').fill('10');
  await page.getByLabel('Stability').fill('500');
  await page.getByRole('button', { name: '6. Review' }).click();
  await page.getByRole('button', { name: 'Create universe' }).click();
  await expect(page.getByRole('heading', { name: 'Reference World' })).toBeVisible();

  await page.getByRole('table').getByRole('link').first().click();
  await page.getByRole('button', { name: 'Advance 1 tick' }).click();
  await expect(page.getByRole('status').filter({ hasText: 'Simulation finished' })).toBeVisible();
  await page.getByRole('button', { name: 'Advance 1 tick' }).click();
  await expect(page.getByTestId('current-tick')).toHaveText('2');

  await page.getByRole('tab', { name: 'History' }).click();
  const cell = (metric: string) => page.getByTestId(`alpha-${metric}`);
  // Each cell shows the value followed by the change against tick 1.
  await expect(cell('population')).toHaveText('102+1');
  await expect(cell('food')).toHaveText('301+101');
  await expect(cell('energy')).toHaveText('100');
  await expect(cell('materials')).toHaveText('120+10');
  await expect(cell('technology')).toHaveText('10');
  await expect(cell('stability')).toHaveText('510+5');

  await page.getByRole('tab', { name: 'Replay' }).click();
  await page.getByRole('button', { name: 'Verify by replay' }).click();
  await expect(page.getByText('Verified: 2 ticks reproduced exactly.')).toBeVisible();
});

test('simulate, branch, compare and export', async ({ page }) => {
  await register(page);
  await createExampleUniverse(page, 'Forked World');
  const universeUrl = new URL(page.url()).pathname;

  await page.getByRole('table').getByRole('link').first().click();
  await simulate(page, 40);
  const rootUrl = new URL(page.url()).pathname;

  // Branch from a historical tick with scarcer resources.
  await page.getByRole('tab', { name: 'History' }).click();
  await page.getByLabel('Inspect tick').fill('20');
  await page.getByRole('button', { name: 'Branch from tick 20' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByLabel('Scenario').selectOption('scarcity');
  await dialog.getByRole('button', { name: 'Create branch' }).click();
  await expect(page.getByRole('heading', { name: 'Resource scarcity', level: 1 })).toBeVisible();
  await expect(page.getByTestId('current-tick')).toHaveText('20');
  await simulate(page, 20);

  // The parent is untouched by the branch.
  await page.goto(rootUrl);
  await expect(page.getByTestId('current-tick')).toHaveText('40');

  await page.goto(universeUrl);
  await expect(page.getByRole('region', { name: 'Timeline graph' }).locator('.react-flow__node')).toHaveCount(2);
  for (const box of await page.getByRole('checkbox').all()) await box.check();
  await page.getByRole('button', { name: 'Compare 2 selected' }).click();
  await expect(page.getByRole('heading', { name: 'Where histories diverge' })).toBeVisible();
  await expect(page.getByText('States first differ at tick 21.')).toBeVisible();
  await expect(page.getByText('Shared lineage up to tick 20.')).toBeVisible();
  await expect(page.getByRole('main')).not.toContainText(/NaN|Infinity/);

  await page.goto(universeUrl);
  const download = page.waitForEvent('download');
  await page.getByRole('button', { name: 'Export' }).click();
  const file = await (await download).path();

  await page.goto('/');
  await page.getByLabel('Universe file to import').setInputFiles(file);
  await expect(page.getByRole('heading', { name: 'Forked World', level: 1 })).toBeVisible();
  expect(new URL(page.url()).pathname).not.toBe(universeUrl);
  await expect(page.getByRole('region', { name: 'Timeline graph' }).locator('.react-flow__node')).toHaveCount(2);
});
