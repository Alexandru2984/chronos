import { defineConfig } from '@playwright/test';
import { session } from './src/session.ts';

export default defineConfig({
  testDir: './tests',
  // One worker and no retries: checks run sequentially and report what they saw first.
  workers: 1,
  fullyParallel: false,
  retries: 0,
  timeout: session.checkTimeoutMs + 15_000,
  reporter: [['line']],
  outputDir: `${session.runDirectory}/raw/playwright`,
  use: {
    baseURL: session.baseUrl,
    browserName: 'chromium',
    headless: true,
    viewport: { width: 1440, height: 900 },
    actionTimeout: session.actionTimeoutMs,
    navigationTimeout: session.actionTimeoutMs * 2,
    colorScheme: 'light',
    locale: 'en-US',
    timezoneId: 'UTC',
    acceptDownloads: true,
    trace: 'off',
    video: 'off',
  },
});
