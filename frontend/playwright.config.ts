import { defineConfig } from "@playwright/test";

const baseURL = process.env.CH_E2E_BASE ?? "http://127.0.0.1:21021";

export default defineConfig({
  testDir: "./e2e",
  timeout: 60_000,
  use: { baseURL },
  workers: 1,
});
