import { expect, test, type Page } from '@playwright/test';

const unique = () => `${Date.now()}-${Math.floor(Math.random() * 10000)}`;

async function registerAndLogin(page: Page): Promise<string> {
  const email = `user-${unique()}@example.com`;
  const password = 'chronos-pass-123';
  await page.goto('/register');
  await page.getByLabel('Display name').fill('Benchmark User');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password (8+ characters)').fill(password);
  await page.getByRole('button', { name: 'Create account' }).click();
  await expect(page.getByRole('heading', { name: 'Universes', exact: true })).toBeVisible();
  return email;
}

test('registration, logout and login', async ({ page }) => {
  const email = await registerAndLogin(page);
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill('chronos-pass-123');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('heading', { name: 'Universes', exact: true })).toBeVisible();
});

test('universe creation, faction creation, simulation, branching and comparison', async ({ page }) => {
  await registerAndLogin(page);

  // Create universe via wizard.
  const universeName = `Chronos E2E ${unique()}`;
  await page.getByRole('link', { name: '+ New universe' }).click();
  await page.getByLabel('Universe name').fill(universeName);
  await page.getByRole('button', { name: '2. Factions' }).click();
  // Add a third faction.
  await page.getByRole('button', { name: '+ Add faction' }).click();
  await expect(page.getByLabel('Faction 3 id')).toHaveValue('faction-3');
  await page.getByLabel('Faction 3 name').fill('Khar Dominion');
  await page.getByRole('button', { name: '4. Review' }).click();
  await page.getByRole('button', { name: 'Create universe' }).click();
  await expect(page.getByRole('heading', { name: universeName })).toBeVisible();

  // Confirm faction appears in Factions tab.
  await page.getByRole('tab', { name: 'Factions' }).click();
  await expect(page.getByLabel('Faction 3 name')).toHaveValue('Khar Dominion');

  // Open root timeline and simulate 4 ticks.
  await page.getByRole('tab', { name: 'Overview' }).click();
  await page.getByRole('link', { name: /Root Timeline/ }).click();
  await expect(page.getByRole('heading', { name: 'Root Timeline' })).toBeVisible();
  await page.getByLabel('Ticks to advance').fill('4');
  await page.getByRole('button', { name: 'Run 4 ticks' }).click();
  await expect(page.getByText('Current tick')).toBeVisible();
  await expect(page.locator('.text-2xl.font-extrabold.ch-mono')).toHaveText('4', { timeout: 20_000 });

  // Fork from tick 2, add divergent event and simulate.
  await page.getByRole('tab', { name: 'Branch timeline' }).click();
  await page.getByLabel('Fork tick').fill('2');
  await page.getByLabel('New timeline name').fill('Cooperative Future');
  await page.getByRole('button', { name: 'Create branch' }).click();
  await expect(page.getByRole('heading', { name: 'Cooperative Future' })).toBeVisible();

  await page.getByRole('tab', { name: 'Events' }).click();
  await page.getByLabel('Stable ID').fill('e2e-aid');
  await page.getByLabel('Name', { exact: true }).fill('Mutual Aid');
  await page.getByLabel('Execution tick').fill('3');
  await page.getByRole('button', { name: 'Create event' }).click();
  await expect(page.getByText('e2e-aid')).toBeVisible();

  await page.getByLabel('Ticks to advance').fill('4');
  await page.getByRole('button', { name: /^Run \d+ ticks$/ }).click();
  await expect(page.locator('.text-2xl.font-extrabold.ch-mono')).toHaveText('6', { timeout: 20_000 });

  // Compare root and child timelines.
  await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: 'Compare' }).click();
  await page.getByLabel('Select 2–8 timelines (first selected is the baseline)').selectOption({ index: 1 });
  await page.getByLabel('Select 2–8 timelines (first selected is the baseline)').selectOption({ index: 1 });
  await page.getByRole('button', { name: 'Compare selected' }).click();
  await expect(page.getByText(/First divergence at tick 3/)).toBeVisible();
});
