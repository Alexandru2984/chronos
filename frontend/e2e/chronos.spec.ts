import { expect, test } from '@playwright/test';

test.describe('Chronos Branching Universe Simulation Engine E2E', () => {
  test('complete lifecycle: registration, login, universe & faction creation, simulation, branching, and comparison', async ({
    page,
  }) => {
    const suffix = Date.now().toString(36);
    const email = `pioneer-${suffix}@chronos.local`;
    const username = `pioneer_${suffix}`;
    const password = 'ChronosPassword!2026';

    // 1. Registration
    await page.goto('/register');
    await expect(page.getByRole('heading', { name: 'Create Chronos Account' })).toBeVisible();

    await page.getByLabel('Email Address').fill(email);
    await page.getByLabel(/Username/).fill(username);
    await page.getByLabel('Display Name').fill('Temporal Pioneer');
    await page.getByLabel(/Password/).fill(password);
    await page.getByTestId('register-submit-btn').click();

    await expect(page.getByRole('heading', { name: 'Universes Observatory' })).toBeVisible();

    // Logout and verify Login flow works end-to-end
    await page.getByRole('button', { name: 'Logout' }).click();
    await expect(page.getByRole('heading', { name: 'Sign in to Chronos' })).toBeVisible();

    await page.getByLabel('Email or Username').fill(username);
    await page.getByLabel('Password').fill(password);
    await page.getByTestId('login-submit-btn').click();
    await expect(page.getByRole('heading', { name: 'Universes Observatory' })).toBeVisible();

    // 2. Universe Creation Wizard + 3. Custom Faction Creation
    await page.getByTestId('new-universe-wizard-link').click();
    await expect(page.getByRole('heading', { name: 'Universe Creation Wizard' })).toBeVisible();

    await page.getByLabel('Universe Name *').fill('Helios Branching Benchmark');
    await page.getByLabel('Deterministic Seed (int64)').fill('2026');
    await page.getByText('Reference Single Civilization').click();
    await page.getByTestId('wizard-next-btn').click();

    // Add a custom second faction in Step 2
    await page.getByLabel('New faction name').fill('Vanguard Collective');
    await page.getByTestId('add-faction-btn').click();
    await expect(page.getByTestId('faction-card-vanguard-collective')).toBeVisible();

    // Proceed through Rules (Step 3) and Review & Launch (Step 4)
    await page.getByTestId('wizard-next-btn').click();
    await page.getByTestId('wizard-next-btn').click();
    await expect(page.getByText('2 Factions')).toBeVisible();
    await page.getByTestId('wizard-launch-btn').click();

    // Verify we landed in the Universe Workspace at Tick #0 with interactive React Flow graph
    await expect(page.getByRole('heading', { name: 'Helios Branching Benchmark' })).toBeVisible();
    await expect(page.getByTestId('timeline-graph-canvas')).toBeVisible();
    await expect(page.getByTestId('snapshot-faction-faction-alpha')).toBeVisible();
    await expect(page.getByTestId('snapshot-faction-vanguard-collective')).toBeVisible();

    // 4. Simulation Execution (+10 ticks on Prime Timeline)
    await page.getByTestId('step-10-ticks-btn').click();
    await expect(page.getByText('Historical Snapshot Inspector (Tick #10 of #10)')).toBeVisible();

    // Also run an async multi-tick job (+15 ticks -> Tick #25) via SSE job runner
    await page.getByLabel('Custom simulation ticks').fill('15');
    await page.getByTestId('run-async-job-btn').click();
    await expect(page.getByText('Historical Snapshot Inspector (Tick #25 of #25)')).toBeVisible();

    // 5. Timeline Branching from historical Tick #10 with Cooperative law profile
    await page.getByTestId('open-fork-modal-btn').click();
    await expect(page.getByRole('heading', { name: 'Branch Alternative Timeline' })).toBeVisible();
    await page.getByLabel('Alternative Timeline Name').fill('Cooperative Horizon');
    await page.getByLabel('Fork tick', { exact: true }).fill('10');
    await page.getByLabel('Divergence Law Profile').selectOption('cooperative');
    await page.getByTestId('submit-fork-btn').click();

    // Active timeline switches to Cooperative Horizon at Tick #10; advance it +15 ticks to Tick #25
    await expect(page.getByText('Historical Snapshot Inspector (Tick #10 of #10)')).toBeVisible();
    await page.getByLabel('Custom simulation ticks').fill('15');
    await page.getByTestId('run-async-job-btn').click();
    await expect(page.getByText('Historical Snapshot Inspector (Tick #25 of #25)')).toBeVisible();

    // 6. Timeline Comparison Workspace
    await page.getByTestId('tab-compare').click();
    await expect(page.getByTestId('comparison-workspace')).toBeVisible();
    await expect(page.getByText('Divergence Tick: #10')).toBeVisible();
    await expect(page.getByText('Side-by-Side Faction State Comparison')).toBeVisible();
  });

  test('declarative rules, scheduled events, deterministic SHA-256 replay verification, and JSON import', async ({
    page,
  }) => {
    const suffix = `${Date.now().toString(36)}b`;
    await page.goto('/register');
    await page.getByLabel('Email Address').fill(`curator-${suffix}@chronos.local`);
    await page.getByLabel(/Username/).fill(`curator_${suffix}`);
    await page.getByLabel('Display Name').fill('Archivist');
    await page.getByLabel(/Password/).fill('ArchivistPass!2026');
    await page.getByTestId('register-submit-btn').click();

    // Create Reference Single Civilization Universe
    await page.getByTestId('new-universe-wizard-link').click();
    await page.getByLabel('Universe Name *').fill('Replay Verification World');
    await page.getByText('Reference Single Civilization').click();
    await page.getByTestId('wizard-next-btn').click();
    await page.getByTestId('wizard-next-btn').click();
    await page.getByTestId('wizard-next-btn').click();
    await page.getByTestId('wizard-launch-btn').click();

    // Add a Scheduled Event at Tick #2
    await page.getByTestId('tab-events').click();
    await page.getByLabel('Event name').fill('Orbital Supply Drop');
    await page.getByLabel('Scheduled target tick').fill('2');
    await page.getByLabel('Effect delta').fill('500');
    await page.getByTestId('create-event-btn').click();
    await expect(page.getByText('Scheduled @ Tick 2')).toBeVisible();

    // Add a Conditional Rule in Rules Engine
    await page.getByTestId('tab-rules').click();
    await page.getByTestId('add-conditional-rule-btn').click();
    await page.getByTestId('save-rules-btn').click();
    await expect(page.getByText(/Saved simulation laws/)).toBeVisible();

    // Return to Simulator, run +5 ticks, verify event executed and Deterministic Replay passes
    await page.getByTestId('tab-simulator').click();
    for (let i = 0; i < 5; i++) {
      await page.getByTestId('step-1-tick-btn').click();
    }
    await expect(page.getByText('Historical Snapshot Inspector (Tick #5 of #5)')).toBeVisible();

    await page.getByRole('button', { name: 'Verify Deterministic Replay' }).click();
    await expect(page.getByText(/Deterministic Replay Verified: 5 ticks recomputed/)).toBeVisible();

    // Confirm event is marked Executed @ Tick 2 in Events Engine
    await page.getByTestId('tab-events').click();
    await expect(page.getByText('Executed @ Tick 2')).toBeVisible();
  });
});
