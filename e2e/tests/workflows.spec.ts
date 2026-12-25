import { expect } from '@playwright/test';
import { check, type Context, Prerequisite } from '../src/check.ts';
import { session } from '../src/session.ts';

const { universe } = session;

/** Read a resource through the API to prove that a UI action was persisted. */
async function stored(context: Context, path: string): Promise<unknown> {
  const response = await context.api.get(path);
  if (!response.ok()) throw new Prerequisite(`GET ${path} returned ${response.status()}`);
  return response.json();
}

async function expectStored(context: Context, path: string, text: string): Promise<void> {
  await expect
    .poll(async () => JSON.stringify(await stored(context, path)), {
      message: `${text} is not persisted`,
      timeout: session.actionTimeoutMs,
    })
    .toContain(text);
}

function pick(data: unknown, paths: string[]): number | undefined {
  for (const root of ['', 'data.timeline.', 'timeline.', 'data.']) {
    for (const path of paths) {
      let value: unknown = data;
      for (const part of `${root}${path}`.split('.')) {
        value = (value as Record<string, unknown> | undefined)?.[part];
      }
      if (value !== undefined && value !== null) return Number(value);
    }
  }
  return undefined;
}

check('UI-01.register-login', 'register, sign out and sign in again', async ({ page, ui }) => {
  const account = session.newAccount;
  await ui.open('register');
  if (!(await ui.has('email', 1500))) {
    await ui.open('login');
    await ui.click('registerLink');
  }
  await ui.fill('email', account.email);
  await ui.fillOptional('username', account.username);
  await ui.fill('password', account.password);
  await ui.fillOptional('confirmPassword', account.password);
  await ui.submit('submitRegister');
  await ui.settle();
  await page.context().clearCookies();
  await page.evaluate(() => {
    localStorage.clear();
    sessionStorage.clear();
  });
  await ui.submitLogin(account);
  await ui.expectSignedIn();
});

check('UI-01.create-universe', 'create a universe with the wizard', async (context) => {
  const { ui } = context;
  await ui.signIn();
  await ui.open('dashboard');
  await ui.click('newUniverse');
  const name = 'Browser Created Universe';
  await ui.fill('universeName', name);
  for (let step = 0; step < 8 && (await ui.has('wizardNext')); step += 1) {
    await ui.click('wizardNext');
  }
  await ui.submit('submitUniverse');
  await expectStored(context, universe.universesPath, name);
  await ui.open('dashboard');
  await expect(ui.page.getByText(name).first()).toBeVisible();
});

check('UI-01.manage-factions', 'add a faction', async (context) => {
  const { ui } = context;
  await ui.signIn();
  await ui.open('factions');
  await ui.click('addFaction');
  const name = 'Browser Faction';
  await ui.fill('factionName', name);
  await ui.submit('submitFaction');
  await expectStored(context, universe.universePath, name);
});

check('UI-01.run-simulation', 'advance the timeline', async (context) => {
  const { ui, details } = context;
  const tick = async (): Promise<number> => {
    const value = pick(await stored(context, universe.timelinePath), universe.currentTickPaths);
    if (value === undefined) throw new Prerequisite('the current tick cannot be read');
    return value;
  };
  await ui.signIn();
  const before = await tick();
  await ui.open('simulation');
  await ui.fillOptional('tickCount', '5');
  await ui.submit('runSimulation');
  await expect
    .poll(tick, { message: 'the timeline did not advance', timeout: session.actionTimeoutMs * 2 })
    .toBeGreaterThan(before);
  details.ticks = { before, after: await tick() };
});

check('UI-02.timeline-graph', 'the graph shows both timelines', async ({ page, ui, details }) => {
  await ui.signIn();
  await ui.open('timelines');
  await ui.find('timelineNode');
  const nodes = await page.locator('.react-flow__node').count();
  details.nodes = nodes;
  expect(nodes, 'the graph shows fewer nodes than timelines').toBeGreaterThanOrEqual(2);
  await expect(page.getByText(universe.branchName).first()).toBeVisible();
});

check('UI-02.branch-timeline', 'branch a timeline', async (context) => {
  const { ui } = context;
  await ui.signIn();
  await ui.open('timelines');
  await ui.click('branch');
  const name = 'Browser Branch';
  await ui.fill('branchName', name);
  await ui.fillOptional('branchTick', '2');
  await ui.submit('submitBranch');
  await expectStored(context, universe.timelinesPath, name);
});

check('UI-02.inspect-snapshot', 'inspect a historical tick', async ({ page, ui, details }) => {
  await ui.signIn();
  await ui.open('history');
  await ui.fill('inspectedTick', String(universe.inspectedTick));
  if (await ui.has('loadSnapshot')) await ui.submit('loadSnapshot');
  // Accept thousands separators in the displayed population.
  const digits = universe.inspectedPopulation.toLocaleString('en-US');
  const pattern = new RegExp(`(?<!\\d)${digits.replaceAll(',', '[,.\\s\\u202f]?')}(?!\\d)`);
  details.expected_population = universe.inspectedPopulation;
  await expect(page.getByText(pattern).first()).toBeVisible();
});

check('UI-02.comparison-charts', 'compare two timelines', async ({ page, ui, details }) => {
  await ui.signIn();
  await ui.open('comparison');
  const boxes = page.getByRole('checkbox');
  for (const box of (await boxes.all()).slice(0, 2)) await box.check();
  if (await ui.has('runComparison')) await ui.click('runComparison');
  const chart = await ui.find('chart');
  const shapes = await chart.locator('path[d], rect[width], circle').count();
  details.shapes = shapes;
  expect(shapes, 'the chart contains no data').toBeGreaterThan(0);
});
