import { expect, test } from '@playwright/test';

test.describe('Chronos Full User Workflows', () => {
  test('register, login, create universe, add faction, simulate, fork timeline, and compare', async ({ page }) => {
    const suffix = Date.now().toString(36);
    const username = `pilot_${suffix}`;
    const email = `pilot_${suffix}@chronos.test`;
    const password = 'ChronosPassword123!';

    // 1. Registration
    await page.goto('/register');
    await page.getByLabel('Email').fill(email);
    await page.getByLabel('Username').fill(username);
    await page.getByLabel('Display Name').fill('Chronos Pilot');
    await page.getByLabel('Password (min 8 chars)').fill(password);
    await page.getByRole('button', { name: 'Register' }).click();
    await expect(page).toHaveURL(/\/$/);
    await expect(page.getByText('Universe Dashboard')).toBeVisible();

    // Logout & Login verification
    await page.getByRole('button', { name: 'Sign out' }).click();
    await expect(page).toHaveURL(/\/login$/);
    await page.getByLabel('Email or Username').fill(username);
    await page.getByLabel('Password').fill(password);
    await page.getByRole('button', { name: 'Sign In' }).click();
    await expect(page).toHaveURL(/\/$/);

    // 2. Universe Creation via Wizard
    await page.getByRole('link', { name: 'New Universe' }).first().click();
    await expect(page).toHaveURL(/\/universes\/new$/);
    await page.getByLabel('Universe Name').fill(`Helios-${suffix}`);
    await page.getByRole('button', { name: /Next: Simulation Laws/i }).click();
    await page.getByRole('button', { name: /Next: Factions & Diplomacy/i }).click();
    await page.getByRole('button', { name: /Create Universe/i }).click();
    await expect(page).toHaveURL(/\/universes\/[0-9a-f-]+$/);

    // 3. Faction Creation
    await page.getByRole('button', { name: 'Factions & Diplomacy' }).click();
    await page.getByLabel('Stable Key').fill('vanguard');
    await page.getByLabel('Name').fill('Vanguard Enclave');
    await page.getByRole('button', { name: /Save Faction/i }).click();
    await expect(page.getByText('Vanguard Enclave')).toBeVisible();

    // 4. Simulation Execution (Step +10 ticks)
    await page.getByRole('button', { name: 'Step +10' }).click();
    await expect(page.getByText(/Current Tick: 10/)).toBeVisible();

    // 5. Timeline Branching (Fork from Tick 5)
    await page.getByRole('button', { name: /Fork Branch/i }).click();
    await page.getByLabel('Branch Name').fill('Cooperative Branch');
    await page.getByLabel(/Fork Tick/i).fill('5');
    await page.getByRole('button', { name: 'Create Branch' }).click();
    await expect(page.getByText(/Active Timeline: Cooperative Branch/)).toBeVisible();
    await expect(page.getByText(/Current Tick: 5/)).toBeVisible();

    // Advance forked branch by +10 ticks -> tick 15
    await page.getByRole('button', { name: 'Step +10' }).click();
    await expect(page.getByText(/Current Tick: 15/)).toBeVisible();

    // 6. Timeline Comparison
    await page.getByRole('link', { name: /Compare Timelines/i }).click();
    await expect(page).toHaveURL(/\/compare$/);
    await expect(page.getByText('Aggregate Outcome Comparison')).toBeVisible();
    await expect(page.getByText('Cooperative Branch')).toBeVisible();
  });
});
