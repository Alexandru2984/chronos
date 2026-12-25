import { test, expect } from '@playwright/test'

test('register login universe simulate branch compare', async ({ page }) => {
  const email = `u${Date.now()}@example.com`
  await page.goto('/register')
  await page.fill('input[placeholder="Display name"]', 'Tester')
  await page.fill('input[placeholder="Email"]', email)
  await page.fill('input[placeholder="Password"]', 'password123')
  await page.click('button:has-text("Register")')
  await page.waitForURL('/')
  // create universe
  await page.fill('input[placeholder="New universe name"]', 'U1')
  await page.click('button:has-text("Create")')
  await page.waitForURL(/\/universes\//)
})
