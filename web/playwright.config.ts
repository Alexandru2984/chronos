import { defineConfig, devices } from '@playwright/test';

const baseURL = process.env.PLAYWRIGHT_BASE_URL ?? 'http://127.0.0.1:5173';

// When the application is already running externally, set
// CHRONOS_E2E_MANUAL=1 and Playwright will not spawn its own servers.
const managed = process.env.CHRONOS_E2E_MANUAL !== '1';

export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  expect: { timeout: 10_000 },
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: process.env.CI ? 'line' : [['list']],
  use: {
    baseURL,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  webServer: managed
    ? [
        {
          command: 'go run ./cmd/server',
          cwd: '../backend',
          url: 'http://127.0.0.1:8080/healthz',
          reuseExistingServer: true,
          timeout: 120_000,
          env: {
            DATABASE_URL:
              process.env.DATABASE_URL ??
              'postgres://chronos:chronos@127.0.0.1:5432/chronos?sslmode=disable',
            PORT: '8080',
            SIM_WORKERS: '2',
          },
        },
        {
          command: 'npm run dev -- --port 5173 --strictPort',
          cwd: '.',
          url: 'http://127.0.0.1:5173',
          reuseExistingServer: true,
          timeout: 120_000,
          env: {
            VITE_API_TARGET: 'http://127.0.0.1:8080',
          },
        },
      ]
    : undefined,
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
  ],
});
