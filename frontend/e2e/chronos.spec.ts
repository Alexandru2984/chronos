import { expect, test } from '@playwright/test';

test.describe('Chronos E2E Workflows', () => {
  test('registration, login, universe & faction creation, simulation, branching, and comparison', async ({ page }) => {
    const suffix = Date.now().toString().slice(-6);
    const email = `pilot${suffix}@chronos.test`;
    const username = `pilot_${suffix}`;
    const password = 'Chronos#Password2026';

    // 1. Register a new account
    await page.goto('/register');
    await page.getByLabel('Email').fill(email);
    await page.getByLabel('Username').fill(username);
    await page.getByLabel('Display Name').fill('Pilot Vance');
    await page.getByLabel('Password').fill(password);
    await page.getByRole('button', { name: /Create account/i }).click();

    await expect(page.getByRole('heading', { name: /Universe Observatory/i })).toBeVisible();

    // Logout and log back in to verify login flow
    await page.getByRole('button', { name: /Sign out/i }).click();
    await expect(page.getByRole('heading', { name: /Sign in to Chronos/i })).toBeVisible();

    await page.getByLabel(/Email or Username/i).fill(username);
    await page.getByLabel('Password').fill(password);
    await page.getByRole('button', { name: /^Sign in$/i }).click();
    await expect(page.getByRole('heading', { name: /Universe Observatory/i })).toBeVisible();

    // 2. Universe creation via Wizard
    await page.getByRole('link', { name: /New Universe/i }).first().click();
    await expect(page.getByRole('heading', { name: /Create New Universe/i })).toBeVisible();
    await page.getByLabel(/Universe Name/i).fill(`Vega Sector ${suffix}`);
    await page.getByLabel(/Description/i).fill('End-to-end deterministic universe test');
    await page.getByRole('button', { name: /Continue/i }).click();

    // 3. Add a second faction inside Step 2 of Wizard
    await page.getByRole('button', { name: /Add Faction/i }).click();
    await expect(page.getByText(/Factions & Civilizations \(2\)/i)).toBeVisible();
    await page.getByRole('button', { name: /Continue/i }).click();

    // Step 3: Create Universe
    await page.getByRole('button', { name: /Create Universe/i }).click();
    await expect(page.getByRole('heading', { name: `Vega Sector ${suffix}` })).toBeVisible();

    // Also test Faction editor tab persistence
    await page.getByRole('button', { name: /Factions & Diplomacy/i }).click();
    await page.getByRole('button', { name: /Add Relationship/i }).click();
    await page.getByRole('button', { name: /Save Factions & Diplomacy/i }).click();
    await expect(page.getByText(/Initial factions and relationships saved/i)).toBeVisible();

    // 4. Simulation execution (step +1 tick and multi-tick run)
    await page.getByRole('button', { name: /Timelines & Simulation/i }).click();
    await page.getByRole('button', { name: /Step \+1 Tick/i }).click();
    await expect(page.getByText('Tick 1').first()).toBeVisible();

    await page.locator('#sim-ticks-input').fill('5');
    await page.getByRole('button', { name: /Run Ticks/i }).click();
    await expect(page.getByText('Tick 6').first()).toBeVisible({ timeout: 15_000 });

    // 5. Timeline branching from historical tick 3
    await page.getByRole('button', { name: /Branch Timeline/i }).click();
    await page.getByLabel(/Branch Name/i).fill('Scarcity Alternative');
    await page.getByLabel(/Historical Fork Tick/i).fill('3');
    await page.getByRole('button', { name: /Create Branch/i }).click();
    await expect(page.getByRole('heading', { name: 'Scarcity Alternative' })).toBeVisible();

    // Add a scheduled event on the branched timeline at tick 4 and advance
    await page.getByRole('button', { name: /^Events$/i }).click();
    await page.getByLabel(/Event Name/i).fill('Harvest Disruption');
    await page.getByRole('button', { name: /Add Event/i }).click();
    await expect(page.getByText('Harvest Disruption')).toBeVisible();

    await page.getByRole('button', { name: /Timelines & Simulation/i }).click();
    await page.locator('#sim-ticks-input').fill('3');
    await page.getByRole('button', { name: /Run Ticks/i }).click();
    await expect(page.getByText('Tick 6').first()).toBeVisible({ timeout: 15_000 });

    // 6. Timeline comparison
    await page.getByRole('button', { name: /^Compare$/i }).click();
    await page.getByRole('button', { name: /Compare Selected/i }).click();
    await expect(page.getByText(/First Divergence: Tick 4/i)).toBeVisible();
    await expect(page.getByText(/Side-by-Side Faction Outcomes/i)).toBeVisible();
  });
});
