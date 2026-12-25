import type { Locator, Page, Request } from '@playwright/test';
import { Prerequisite, Unresolved } from './check.ts';
import { type Credentials, session } from './session.ts';
import { locate, uiMap } from './ui-map.ts';

const variables: Record<string, string> = {
  universeId: session.universe.id,
  timelineId: session.universe.rootId,
  universeName: session.universe.name,
  branchName: session.universe.branchName,
};

function substitute(text: string): string {
  return text.replaceAll(/\{(\w+)\}/g, (match, name: string) => variables[name] ?? match);
}

let signedInState: Awaited<ReturnType<ReturnType<Page['context']>['storageState']>> | undefined;

/** Drives an unknown interface through the candidates of the UI map. */
export class Ui {
  /** Form or dialog that contains the most recently filled field. */
  private scope: Locator | undefined;
  private pending = 0;

  constructor(readonly page: Page) {
    // Event streams stay open by design and must not delay the end of loading.
    const counted = (request: Request): boolean => request.resourceType() !== 'eventsource';
    page.on('request', (request) => (this.pending += counted(request) ? 1 : 0));
    page.on('requestfinished', (request) => (this.pending -= counted(request) ? 1 : 0));
    page.on('requestfailed', (request) => (this.pending -= counted(request) ? 1 : 0));
  }

  /** First visible match of any candidate, in the order of the map. */
  async find(
    key: string,
    timeout = session.actionTimeoutMs,
    root: Page | Locator = this.page,
  ): Promise<Locator> {
    const candidates = uiMap.elements[key];
    if (candidates === null) throw new Unresolved(`a reviewer confirmed that ${key} is absent`);
    if (!candidates?.length) throw new Unresolved(`the UI map does not describe ${key}`);
    const locators = candidates.map((candidate) =>
      locate(
        root,
        Object.fromEntries(
          Object.entries(candidate).map(([name, value]) => [name, substitute(value)]),
        ),
      ),
    );
    const deadline = Date.now() + timeout;
    do {
      for (const locator of locators) {
        for (const match of (await locator.all()).slice(0, 20)) {
          if (await match.isVisible().catch(() => false)) return match;
        }
      }
      await this.page.waitForTimeout(100);
    } while (Date.now() < deadline);
    throw new Unresolved(`no visible element matches ${key}`);
  }

  async has(key: string, timeout = 500): Promise<boolean> {
    try {
      await this.find(key, timeout);
      return true;
    } catch (error) {
      if (error instanceof Unresolved) return false;
      throw error;
    }
  }

  async click(key: string): Promise<void> {
    await (await this.find(key)).click();
  }

  async fill(key: string, value: string): Promise<void> {
    const field = await this.find(key);
    await field.fill(value);
    const container = field.locator(
      'xpath=ancestor::*[self::form or self::dialog or @role="dialog"][1]',
    );
    this.scope = (await container.count()) ? container : undefined;
  }

  /**
   * Submit the form that was just filled. Searching it first avoids pressing a button with a
   * similar name outside of the form, typically the one that opened it.
   */
  async submit(key: string): Promise<void> {
    if (this.scope && (await this.scope.isVisible().catch(() => false))) {
      try {
        await (await this.find(key, 500, this.scope)).click();
        return;
      } catch (error) {
        if (!(error instanceof Unresolved)) throw error;
      }
    }
    await this.click(key);
  }

  async fillOptional(key: string, value: string): Promise<void> {
    if (await this.has(key)) await this.fill(key, value);
  }

  /** Follow the navigation steps of a page; failures mean the page was never reached. */
  async open(name: string): Promise<void> {
    const steps = uiMap.pages[name];
    if (!steps) throw new Unresolved(`the UI map does not describe the page ${name}`);
    for (const step of steps) {
      if (step.goto !== undefined) {
        await this.navigate(substitute(step.goto));
      } else if (step.open) {
        if (step.optional && !(await this.has(step.open, 1000))) continue;
        await this.click(step.open);
      }
    }
    await this.settle();
  }

  /** A redirect of the application may interrupt a navigation, which is then repeated. */
  private async navigate(path: string): Promise<void> {
    for (let attempt = 0; ; attempt += 1) {
      try {
        await this.page.goto(path, { waitUntil: 'load' });
        return;
      } catch (error) {
        const interrupted = error instanceof Error && error.message.includes('interrupted by');
        if (!interrupted || attempt === 2) throw error;
        await this.settle();
      }
    }
  }

  /** Wait until no request was pending for 200 ms, for at most 1.5 seconds. */
  async settle(): Promise<void> {
    let quietSince = Date.now();
    const deadline = quietSince + 1500;
    while (Date.now() - quietSince < 200 && Date.now() < deadline) {
      await this.page.waitForTimeout(50);
      if (this.pending > 0) quietSince = Date.now();
    }
  }

  async submitLogin(account: Credentials, password = account.password): Promise<void> {
    await this.open('login');
    await this.fill('email', account.email);
    await this.fill('password', password);
    await this.submit('submitLogin');
  }

  async expectSignedIn(): Promise<void> {
    if (!(await this.has('signedIn', session.actionTimeoutMs))) {
      throw new Error('the application shows no authenticated view');
    }
  }

  /** Sign in as the seeded account; not under test, so failures block the check. */
  async signIn(): Promise<void> {
    try {
      if (signedInState) {
        await this.page.context().setStorageState(signedInState);
        await this.open('dashboard');
        if (await this.has('signedIn', 1500)) return;
      }
      await this.submitLogin(session.account);
      await this.expectSignedIn();
      signedInState = await this.page.context().storageState();
    } catch (error) {
      throw new Prerequisite(`sign-in failed: ${error instanceof Error ? error.message : error}`);
    }
  }
}
