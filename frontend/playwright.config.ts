import { defineConfig, devices } from '@playwright/test';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const externalBaseUrl = process.env.PLAYWRIGHT_BASE_URL;
const e2ePort = process.env.CHRONOS_E2E_PORT || '18089';
const baseURL = externalBaseUrl || `http://127.0.0.1:${e2ePort}`;

export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  expect: {
    timeout: 10_000,
  },
  fullyParallel: false,
  workers: 1,
  reporter: 'list',
  use: {
    baseURL,
    trace: 'retain-on-failure',
    headless: true,
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
  ],
  webServer: externalBaseUrl
    ? undefined
    : {
        command: `go run ./cmd/chronos`,
        cwd: path.resolve(__dirname, '../backend'),
        url: `${baseURL}/readyz`,
        reuseExistingServer: false,
        timeout: 60_000,
        env: {
          ...process.env,
          HTTP_ADDR: `127.0.0.1:${e2ePort}`,
          STATIC_DIR: path.resolve(__dirname, './dist'),
          CHRONOS_E2E_MEMSTORE: process.env.DATABASE_URL ? 'false' : 'true',
          CSRF_SECRET: 'playwright-e2e-csrf-secret-chronos-2026',
        },
      },
});
