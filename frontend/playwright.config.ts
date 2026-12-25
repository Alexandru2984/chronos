import { defineConfig, devices } from '@playwright/test';

// With E2E_BASE_URL the tests run against an already running deployment.
// Otherwise they start the backend and a preview of the production build; the
// backend then needs CHRONOS_DATABASE_URL pointing at a disposable database.
const external = process.env.E2E_BASE_URL;
const port = process.env.E2E_PORT ?? '18440';
const apiPort = process.env.E2E_API_PORT ?? '18441';
const api = `http://127.0.0.1:${apiPort}`;
const env = Object.fromEntries(Object.entries(process.env).filter((e): e is [string, string] => e[1] !== undefined));

export default defineConfig({
  testDir: './e2e',
  timeout: 90_000,
  workers: 2,
  retries: process.env.CI ? 1 : 0,
  forbidOnly: Boolean(process.env.CI),
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: { baseURL: external ?? `http://127.0.0.1:${port}`, trace: 'retain-on-failure' },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  ...(external
    ? {}
    : {
        webServer: [
          {
            command: 'go run ./cmd/chronos',
            cwd: '../backend',
            url: `${api}/readyz`,
            timeout: 180_000,
            env: { ...env, CHRONOS_LISTEN_ADDR: `127.0.0.1:${apiPort}`, CHRONOS_AUTH_RATE_PER_MINUTE: '600' },
          },
          {
            command: `npm run build && npx vite preview --host 127.0.0.1 --port ${port} --strictPort`,
            url: `http://127.0.0.1:${port}`,
            timeout: 120_000,
            env: { ...env, CHRONOS_API_TARGET: api },
          },
        ],
      }),
});
