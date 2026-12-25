import { test, expect } from "@playwright/test";

/**
 * End-to-end workflow: register -> create universe (with faction) ->
 * run simulation -> fork timeline -> compare timelines.
 * Requires a running Chronos stack (CH_E2E_BASE, default http://127.0.0.1:21021).
 */

function uniqEmail() {
  return `e2e-${Date.now()}-${Math.floor(Math.random() * 1e6)}@example.test`;
}

test("register, create universe with faction, simulate, fork and compare", async ({ page }) => {
  test.setTimeout(120_000);
  const email = uniqEmail();

  // Register
  await page.goto("/");
  await page.getByRole("tab", { name: "Register" }).click();
  await page.getByLabel("Display name").fill("E2E Tester");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page.getByRole("heading", { name: "Your universes" })).toBeVisible();

  // Create universe via wizard
  await page.getByRole("button", { name: "+ New universe" }).click();
  await page.getByLabel("Name *").first().fill("E2E Verse");
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByLabel("Name *").first().fill("Alpha Civ");
  await page.getByLabel("Population").fill("100");
  await page.getByRole("button", { name: "Next" }).click();
  await page.getByRole("button", { name: "Create universe" }).click();

  // Open universe (card button contains the name)
  await page.getByRole("button", { name: /E2E Verse/ }).first().click();
  await expect(page.getByRole("heading", { name: "E2E Verse" })).toBeVisible();

  // Faction exists
  await page.getByRole("tab", { name: "Factions" }).click();
  await expect(page.getByText("Alpha Civ")).toBeVisible();

  // Simulate on root timeline
  await page.getByRole("tab", { name: "Timelines & Simulation" }).click();
  await page.getByLabel("Ticks to run (1–1000)").fill("3");
  await page.getByRole("button", { name: "Run simulation" }).click();
  await expect(page.getByText(/completed/)).toBeVisible({ timeout: 30_000 });

  // Fork at tick 2
  await page.getByLabel("New timeline name").fill("Alt Future");
  await page.getByLabel("Fork tick").selectOption("2");
  await page.getByRole("button", { name: "Fork", exact: true }).click();
  await expect(page.getByRole("heading", { name: /Simulation control — Alt Future/ })).toBeVisible();

  // Simulate the child a little
  await page.getByLabel("Ticks to run (1–1000)").fill("2");
  await page.getByRole("button", { name: "Run simulation" }).click();
  await expect(page.getByText(/completed/)).toBeVisible({ timeout: 30_000 });

  // Compare root vs fork
  await page.getByRole("tab", { name: "Compare" }).click();
  await page.getByLabel("Timeline A").selectOption({ index: 1 });
  await page.getByLabel("Timeline B").selectOption({ index: 2 });
  await page.getByRole("button", { name: "Compare" }).click();
  await expect(page.getByText(/Side-by-side state/)).toBeVisible({ timeout: 15_000 });
  await expect(page.getByRole("cell", { name: "Alpha Civ" })).toBeVisible();
});

test("login with wrong password shows an error", async ({ page }) => {
  await page.goto("/");
  await page.getByLabel("Email").fill(uniqEmail());
  await page.getByLabel("Password").fill("wrong-password");
  await page.getByRole("button", { name: "Log in" }).click();
  await expect(page.getByRole("alert")).toContainText("invalid email or password");
});
