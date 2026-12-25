import { createHash } from 'node:crypto';
import { appendFileSync, mkdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { type APIRequestContext, type Page, request, test } from '@playwright/test';
import { session } from './session.ts';
import { uiMap } from './ui-map.ts';
import { Ui } from './ui.ts';

/** The control could not be found with the current UI map. */
export class Unresolved extends Error {}
/** An earlier step that is not under test failed. */
export class Prerequisite extends Error {}
/** Only a fraction of the inspected items satisfied the check. */
export class Partial extends Error {
  constructor(message: string, readonly fraction: number) {
    super(message);
  }
}

export interface Issue {
  kind: 'console_error' | 'page_error' | 'failed_request';
  page: string;
  message: string;
}

export interface Screenshot {
  path: string;
  sha256: string;
  page: string;
  viewport: string;
  width: number;
  height: number;
}

export interface Context {
  page: Page;
  ui: Ui;
  api: APIRequestContext;
  details: Record<string, unknown>;
  issues: Issue[];
  /** Screenshots listed with the result of this check. */
  screenshots: Screenshot[];
  capture(viewport: string, name: string): Promise<Screenshot>;
}

const output = join(session.runDirectory, 'raw', 'browser.jsonl');

function redact(text: string): string {
  const secrets = [session.account.password, session.newAccount.password];
  return secrets.reduce((value, secret) => value.replaceAll(secret, '[redacted]'), text);
}

function classify(error: unknown): { status: string; fraction: number | null; blame: string } {
  if (error instanceof Partial) {
    return { status: 'partially_passed', fraction: error.fraction, blame: 'participant' };
  }
  if (error instanceof Prerequisite) {
    return { status: 'blocked', fraction: null, blame: 'undetermined' };
  }
  if (error instanceof Unresolved) {
    return uiMap.status === 'default'
      ? { status: 'not_tested', fraction: null, blame: 'undetermined' }
      : { status: 'failed', fraction: 0, blame: 'participant' };
  }
  return { status: 'failed', fraction: 0, blame: 'participant' };
}

function watch(page: Page, issues: Issue[]): void {
  const origin = new URL(session.baseUrl).origin;
  const add = (kind: Issue['kind'], message: string): void => {
    const location = new URL(page.url(), origin).pathname;
    issues.push({ kind, page: location, message: redact(message).slice(0, 500) });
  };
  page.on('console', (message) => {
    if (message.type() === 'error') add('console_error', message.text());
  });
  page.on('pageerror', (error) => add('page_error', error.message));
  page.on('response', (response) => {
    if (response.status() >= 400 && response.url().startsWith(origin)) {
      const path = new URL(response.url()).pathname;
      add('failed_request', `${response.request().method()} ${path}: ${response.status()}`);
    }
  });
  page.on('requestfailed', (failed) => {
    const reason = failed.failure()?.errorText ?? 'unknown';
    // Navigating away cancels requests and event streams; that is not an application error.
    if (failed.url().startsWith(origin) && reason !== 'net::ERR_ABORTED') {
      add('failed_request', `${failed.method()} ${new URL(failed.url()).pathname}: ${reason}`);
    }
  });
}

function limited<T>(work: Promise<T>): Promise<T> {
  let timer: NodeJS.Timeout;
  const limit = new Promise<never>((_, reject) => {
    const message = `the check did not finish within ${session.checkTimeoutMs} ms`;
    timer = setTimeout(() => reject(new Error(message)), session.checkTimeoutMs);
  });
  return Promise.race([work, limit]).finally(() => clearTimeout(timer));
}

/** Declare the implementation of one rubric check. */
export function check(id: string, title: string, body: (context: Context) => Promise<void>): void {
  if (!session.selectedChecks.includes(id)) return;
  test(`${id}: ${title}`, async ({ page, browser }) => {
    const started = performance.now();
    const issues: Issue[] = [];
    const screenshots: Screenshot[] = [];
    const details: Record<string, unknown> = {};
    const api = await request.newContext({
      baseURL: session.baseUrl,
      extraHTTPHeaders: session.apiHeaders,
    });
    const capture = async (viewport: string, name: string): Promise<Screenshot> => {
      const path = `screenshots/${viewport}/${name}.png`;
      const file = join(session.runDirectory, path);
      mkdirSync(dirname(file), { recursive: true });
      const size = page.viewportSize();
      await page.screenshot({ path: file, animations: 'disabled', caret: 'hide' });
      return {
        path,
        sha256: createHash('sha256').update(readFileSync(file)).digest('hex'),
        page: name,
        viewport,
        width: size?.width ?? 0,
        height: size?.height ?? 0,
      };
    };
    watch(page, issues);
    let result: { status: string; fraction: number | null; blame: string | null };
    let message = 'Observed behaviour matches';
    try {
      const ui = new Ui(page);
      await limited(body({ page, ui, api, details, issues, screenshots, capture }));
      result = { status: 'passed', fraction: 1, blame: null };
    } catch (error) {
      result = classify(error);
      // Playwright appends call logs below the first line.
      const text = error instanceof Error ? error.message : String(error);
      message = redact(text.replaceAll(/\u001b\[\d+m/g, '').split('\n')[0] ?? 'unknown error');
      await page
        .screenshot({ path: join(session.runDirectory, 'screenshots', 'failures', `${id}.png`) })
        .then(() => (details.failure_screenshot = `screenshots/failures/${id}.png`))
        .catch(() => undefined);
    }
    await api.dispose();
    const line = {
      check_id: id,
      status: result.status,
      fraction: result.fraction,
      attribution: result.blame,
      message,
      details,
      duration_ms: Math.round(performance.now() - started),
      browser: `chromium ${browser.version()}`,
      issues,
      screenshots,
    };
    appendFileSync(output, `${JSON.stringify(line)}\n`);
  });
}
