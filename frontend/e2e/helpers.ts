import { expect, type Page } from '@playwright/test';

export const PASSWORD = 'synthetic-e2e-password';

/** A fresh synthetic account per call keeps tests independent. */
export function newEmail(): string {
  return `e2e-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}@example.test`;
}

export async function register(page: Page, name = 'Test Explorer'): Promise<string> {
  const email = newEmail();
  await page.goto('/register');
  await page.getByLabel('Display name').fill(name);
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill(PASSWORD);
  await page.getByRole('button', { name: 'Create account' }).click();
  await expect(page.getByRole('heading', { name: 'Universes' })).toBeVisible();
  return email;
}

export async function createExampleUniverse(page: Page, name: string): Promise<void> {
  await page.goto('/universes/new');
  await page.getByLabel('Universe name').fill(name);
  await page.getByLabel('Starting point').selectOption('example');
  await page.getByRole('button', { name: '6. Review' }).click();
  await page.getByRole('button', { name: 'Create universe' }).click();
  await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
}

/** Runs a job from the timeline page and waits for it to finish. */
export async function simulate(page: Page, ticks: number): Promise<void> {
  const panel = page.getByRole('region', { name: 'Simulation control' });
  await panel.getByLabel('Ticks').fill(String(ticks));
  await panel.getByRole('button', { name: 'Run simulation' }).click();
  await expect(panel.getByRole('status')).toHaveText(`Simulation finished: ${ticks} ticks committed.`, { timeout: 60_000 });
}
