import { expect } from '@playwright/test';
import {
  check,
  type Context,
  type Issue,
  Partial,
  type Screenshot,
  Unresolved,
} from '../src/check.ts';
import { session } from '../src/session.ts';

const VIEWPORTS = [
  { name: 'desktop-1440x900', width: 1440, height: 900 },
  { name: 'laptop-1280x800', width: 1280, height: 800 },
  { name: 'mobile-390x844', width: 390, height: 844 },
];
const CORE_PAGES = [
  'dashboard',
  'universe',
  'factions',
  'timelines',
  'history',
  'comparison',
  'rules',
  'events',
  'exchange',
];

check('UI-03.rule-editor', 'edit simulation rules', async ({ page, ui, details }) => {
  await ui.signIn();
  await ui.open('rules');
  const controls = page.locator('input:enabled:visible, select:enabled:visible, textarea:visible');
  await controls.first().waitFor({ timeout: session.actionTimeoutMs }).catch(() => {
    throw new Unresolved('no editable rule control is visible');
  });
  details.controls = await controls.count();
});

check('UI-03.event-editor', 'open and fill the event editor', async ({ ui }) => {
  await ui.signIn();
  await ui.open('events');
  if (await ui.has('addEvent')) await ui.click('addEvent');
  await ui.fill('eventName', 'Browser event');
  expect(await (await ui.find('eventName')).inputValue()).toBe('Browser event');
  await ui.find('submitEvent');
});

check('UI-03.import-export', 'export a file and offer an import', async (context) => {
  const { page, ui, details } = context;
  await ui.signIn();
  await ui.open('exchange');
  const [download] = await Promise.all([
    page.waitForEvent('download', { timeout: session.actionTimeoutMs * 2 }),
    ui.click('export'),
  ]);
  details.file = download.suggestedFilename();
  expect(await download.failure(), 'the export download failed').toBeNull();
  // File inputs are commonly hidden behind a styled button.
  const imports = await page.locator('input[type=file], textarea').count();
  expect(imports, 'the page offers no import control').toBeGreaterThan(0);
});

check('UI-04.form-errors', 'a failed login shows an error', async ({ ui }) => {
  await ui.submitLogin(session.account, 'Wrong-password-0!');
  await ui.find('errorMessage');
  expect(await ui.has('signedIn', 500), 'a wrong password signed the user in').toBe(false);
});

interface Control {
  named: boolean;
  description: string;
}

interface Survey {
  reached: string[];
  unresolved: string[];
  overflowing: Record<string, string[]>;
  controls: Control[];
  issues: Issue[];
  screenshots: Screenshot[];
}

let completedSurvey: Survey | undefined;

function readControls(name: string): Control[] {
  const selector = 'input:not([type=hidden]), select, textarea, button, a[href]';
  return [...document.querySelectorAll<HTMLElement>(selector)]
    .filter((element) => element.checkVisibility())
    .map((element) => {
      const references = (element.getAttribute('aria-labelledby') ?? '').split(/\s+/);
      const labels = 'labels' in element ? (element as HTMLInputElement).labels : null;
      // A placeholder disappears while typing and is not accepted as a label.
      const accessibleName = [
        element.getAttribute('aria-label'),
        ...references.map((id) => document.getElementById(id)?.textContent),
        ...[...(labels ?? [])].map((label) => label.textContent),
        element.getAttribute('title'),
        element.matches('button, a') ? element.textContent : null,
        element.querySelector('svg title')?.textContent,
        element.querySelector('img[alt]')?.getAttribute('alt'),
      ].find((text) => text?.trim());
      const id = element.id ? `#${element.id}` : '';
      const description = `${name}: ${element.tagName.toLowerCase()}${id}`;
      return { named: Boolean(accessibleName), description };
    });
}

/**
 * Visit every reachable core page once and collect the evidence of all page-level checks.
 *
 * Pages are reached at desktop size and then resized, so that a navigation menu that collapses on
 * small screens does not hide the layouts under test. Checks share the result within a run.
 */
async function survey(context: Context): Promise<Survey> {
  if (!completedSurvey) completedSurvey = await performSurvey(context);
  const { reached, unresolved } = completedSurvey;
  context.details.pages = { reached, unresolved };
  context.screenshots.push(
    ...completedSurvey.screenshots.filter((shot) => !context.screenshots.includes(shot)),
  );
  if (reached.length < 3) throw new Unresolved(`only ${reached.length} core pages were reachable`);
  return completedSurvey;
}

async function performSurvey(context: Context): Promise<Survey> {
  const { page, ui } = context;
  const result: Survey = {
    reached: [],
    unresolved: [],
    overflowing: {},
    controls: [],
    issues: [],
    screenshots: [],
  };
  const inspect = async (name: string): Promise<void> => {
    result.reached.push(name);
    result.controls.push(...(await page.evaluate(readControls, name)));
    for (const viewport of VIEWPORTS) {
      await page.setViewportSize({ width: viewport.width, height: viewport.height });
      await page.waitForTimeout(150);
      result.screenshots.push(await context.capture(viewport.name, name));
      const excess = await page.evaluate(() => {
        const root = document.documentElement;
        return root.scrollWidth - root.clientWidth;
      });
      // One pixel tolerates fractional layout rounding.
      if (excess > 1) (result.overflowing[viewport.name] ??= []).push(name);
    }
    await page.setViewportSize({ width: 1440, height: 900 });
  };
  await ui.open('login');
  await inspect('login');
  await ui.signIn();
  // Probing the session before signing in legitimately produces 401 responses.
  const before = context.issues.length;
  for (const name of CORE_PAGES) {
    try {
      await ui.open(name);
    } catch (error) {
      if (!(error instanceof Unresolved)) throw error;
      result.unresolved.push(name);
      continue;
    }
    await inspect(name);
  }
  result.issues = context.issues.slice(before);
  return result;
}

check('UI-04.clean-console', 'core pages load without errors', async (context) => {
  const { issues } = await survey(context);
  const [first] = issues;
  expect(issues.length, `${first?.kind} on ${first?.page}: ${first?.message}`).toBe(0);
});

check('UI-05.no-overflow', 'core pages fit every viewport', async (context) => {
  const { overflowing } = await survey(context);
  context.details.overflowing = overflowing;
  const failed = Object.keys(overflowing).length;
  const message = `horizontal overflow on ${JSON.stringify(overflowing)}`;
  if (failed === VIEWPORTS.length) throw new Error(message);
  if (failed) throw new Partial(message, Number((1 - failed / VIEWPORTS.length).toFixed(4)));
});

check('UI-06.labelled-controls', 'form controls have accessible names', async (context) => {
  const { controls } = await survey(context);
  const unnamed = controls.filter((control) => !control.named);
  context.details.controls = controls.length;
  context.details.unnamed = unnamed.slice(0, 50).map((control) => control.description);
  if (!controls.length) throw new Unresolved('no form controls were found');
  const message = `${unnamed.length} of ${controls.length} controls have no accessible name`;
  if (unnamed.length === controls.length) throw new Error(message);
  if (unnamed.length) {
    const fraction = Number((1 - unnamed.length / controls.length).toFixed(4));
    throw new Partial(message, Math.min(0.9999, Math.max(0.0001, fraction)));
  }
});

check('UI-06.keyboard-login', 'sign in without a pointer', async ({ page, ui }) => {
  await ui.open('login');
  const focusByTab = async (key: string): Promise<void> => {
    const target = await ui.find(key);
    for (let presses = 0; presses < 40; presses += 1) {
      if (await target.evaluate((element) => element === document.activeElement)) return;
      await page.keyboard.press('Tab');
    }
    throw new Error(`${key} cannot be reached with the Tab key`);
  };
  await focusByTab('email');
  await page.keyboard.type(session.account.email);
  await focusByTab('password');
  await page.keyboard.type(session.account.password);
  await page.keyboard.press('Enter');
  await ui.expectSignedIn();
});
