import { expect, test, type Page } from '@playwright/test';

function uniqueEmail(prefix: string): string {
  return `${prefix}-${Date.now()}-${Math.floor(Math.random() * 1e6)}@example.com`;
}

async function registerViaUI(page: Page, email: string, password: string, name: string) {
  await page.goto('/register');
  await page.getByLabel(/^Display name/).fill(name);
  await page.getByLabel(/^Email/).fill(email);
  await page.getByLabel(/^Password/).fill(password);
  await page.getByLabel(/^Confirm password/).fill(password);
  await page.getByRole('button', { name: 'Create account' }).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByRole('heading', { name: 'Your universes' })).toBeVisible();
}

async function addFactionInWizard(page: Page, stableId: string, name: string) {
  await page.getByRole('button', { name: '+ Add faction' }).click();
  const dialog = page.getByRole('dialog', { name: 'Add faction' });
  await expect(dialog).toBeVisible();
  await dialog.getByLabel(/^Stable ID/).fill(stableId);
  await dialog.getByLabel(/^Name/).fill(name);
  await dialog.getByRole('button', { name: 'Add faction' }).click();
  await expect(dialog).not.toBeVisible();
  await expect(page.getByText(stableId, { exact: true })).toBeVisible();
}

test.describe('Chronos end-to-end workflows', () => {
  test('registration, logout and login', async ({ page }) => {
    const email = uniqueEmail('auth');
    const password = 'password123';
    await registerViaUI(page, email, password, 'E2E Auth');

    // Logout from desktop navigation.
    await page.getByRole('button', { name: 'Sign out' }).first().click();
    await expect(page).toHaveURL(/\/login$/);

    // Wrong password shows an error.
    await page.getByLabel(/^Email/).fill(email);
    await page.getByLabel(/^Password/).fill('wrong-password');
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page.getByRole('alert')).toContainText(/invalid email or password/i);

    // Correct login succeeds.
    await page.getByLabel(/^Password/).fill(password);
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page).toHaveURL(/\/$/);
    await expect(page.getByRole('heading', { name: 'Your universes' })).toBeVisible();

    // Settings profile update works and persists.
    await page.getByRole('link', { name: 'Settings' }).click();
    await expect(page.getByRole('heading', { name: 'Settings' })).toBeVisible();
    await page.getByLabel('Display name').fill('Renamed Auth');
    await page.getByRole('button', { name: 'Save profile' }).click();
    await expect(page.getByText('Profile updated.')).toBeVisible();
    await page.reload();
    await expect(page.getByLabel('Display name')).toHaveValue('Renamed Auth');
  });

  test('universe creation, faction creation, simulation, branching and comparison', async ({ page }) => {
    const email = uniqueEmail('flow');
    const universeName = `E2E Universe ${Date.now()}`;
    await registerViaUI(page, email, 'password123', 'E2E Flow');

    // Universe creation wizard.
    await page.getByRole('link', { name: 'New universe' }).click();
    await expect(page).toHaveURL(/\/universes\/new$/);
    await page.getByLabel(/^Name/).fill(universeName);
    await page.getByLabel('Description').fill('Created by Playwright end-to-end test');
    await page.getByLabel('Simulation seed').fill('123');
    await page.getByRole('button', { name: 'Next', exact: true }).click();

    // Factions step.
    await addFactionInWizard(page, 'alpha', 'Alpha');
    await addFactionInWizard(page, 'beta', 'Beta');
    await page.getByRole('button', { name: 'Next', exact: true }).click();

    // Relationships step.
    const relSelects = page.locator('select');
    await relSelects.nth(0).selectOption('alpha');
    await relSelects.nth(1).selectOption('beta');
    await page.getByLabel('Score (-100 to 100)').fill('30');
    await page.getByRole('button', { name: 'Add relationship' }).click();
    await expect(page.getByText('cooperation +30')).toBeVisible();
    await page.getByRole('button', { name: 'Next', exact: true }).click();

    // Rules step (defaults are valid), Events step (none), Review.
    await page.getByRole('button', { name: 'Next', exact: true }).click();
    await page.getByRole('button', { name: 'Next', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'Review & create' })).toBeVisible();
    await page.getByRole('button', { name: 'Create universe' }).click();
    await expect(page).toHaveURL(/\/universes\/[0-9a-f-]+$/);
    await expect(page.getByRole('heading', { name: new RegExp(universeName) })).toBeVisible();

    // Add a third faction through the universe editor.
    await page.getByRole('tab', { name: /Factions/ }).click();
    await page.getByRole('button', { name: '+ Add faction' }).click();
    const factionDialog = page.getByRole('dialog', { name: 'Add faction' });
    await factionDialog.getByLabel(/^Stable ID/).fill('gamma');
    await factionDialog.getByLabel(/^Name/).fill('Gamma');
    await factionDialog.getByRole('button', { name: 'Add faction' }).click();
    await expect(factionDialog).not.toBeVisible();
    await expect(page.getByRole('heading', { name: 'Gamma' })).toBeVisible();

    // Open root timeline.
    await page.getByRole('tab', { name: /Timelines/ }).click();
    await page.getByRole('link', { name: 'Open' }).first().click();
    await expect(page).toHaveURL(/\/timelines\/[0-9a-f-]+$/);
    const rootTimelineUrl = page.url();

    // Advance root timeline 2 ticks asynchronously and observe committed state.
    await page.getByLabel('Ticks to advance').fill('2');
    await page.getByRole('button', { name: 'Advance 2' }).click();
    await expect(page.getByText('Simulation job')).toBeVisible();
    await expect(page.getByText('tick 2', { exact: true }).first()).toBeVisible({ timeout: 20_000 });
    await expect(page.getByText('SHA-256', { exact: false }).first()).toBeVisible();

    // Verify deterministic replay from the UI.
    await page.getByRole('button', { name: 'Verify deterministic replay' }).click();
    await expect(page.getByText(/Replay verified/)).toBeVisible();

    // Fork at tick 2.
    await page.getByRole('button', { name: 'Fork', exact: true }).click();
    const forkDialog = page.getByRole('dialog', { name: 'Fork timeline' });
    await forkDialog.getByLabel(/^Name/).fill('Cooperative Future');
    await forkDialog.getByRole('button', { name: 'Create branch' }).click();
    await expect(page).toHaveURL(/\/timelines\/[0-9a-f-]+$/);
    await expect(page.getByText('fork of Root Timeline @ 2')).toBeVisible();
    const childTimelineUrl = page.url();
    expect(childTimelineUrl).not.toBe(rootTimelineUrl);

    // Add a scheduled event on the child and advance one tick.
    await page.getByRole('button', { name: '+ Add event' }).click();
    const eventDialog = page.getByRole('dialog', { name: 'Add event' });
    await eventDialog.getByLabel(/^Event ID/).fill('boost');
    await eventDialog.getByLabel(/^Name/).fill('Great Harvest');
    await eventDialog.getByLabel('Target faction').selectOption('alpha');
    await eventDialog.getByLabel('Food delta').fill('500');
    await eventDialog.getByRole('button', { name: 'Create event' }).click();
    await expect(eventDialog).not.toBeVisible();
    await expect(page.getByText('Great Harvest')).toBeVisible();
    await page.getByRole('button', { name: '+1 tick' }).click();
    await expect(page.getByText('tick 3', { exact: true }).first()).toBeVisible({ timeout: 20_000 });
    await expect(page.getByText(/Executed at tick: 3/)).toBeVisible();

    // Return to root, advance one more tick so timelines share a comparison tick.
    await page.goto(rootTimelineUrl);
    await expect(page.getByText('tick 2', { exact: true }).first()).toBeVisible({ timeout: 15_000 });
    await page.getByRole('button', { name: '+1 tick' }).click();
    await expect(page.getByText('tick 3', { exact: true }).first()).toBeVisible({ timeout: 20_000 });

    // Compare the two timelines from the header link.
    await page.getByRole('main').getByRole('link', { name: 'Compare' }).click();
    await expect(page).toHaveURL(/\/compare\?/);
    await expect(page.getByRole('heading', { name: 'Compare timelines' })).toBeVisible();
    await expect(page.getByText('Diverged at tick 3')).toBeVisible({ timeout: 20_000 });
    await expect(page.getByText('boost @ 3')).toBeVisible();
    await expect(page.getByText('Historical trends')).toBeVisible();
    await expect(page.getByText('Food over time')).toBeVisible();
  });
});
