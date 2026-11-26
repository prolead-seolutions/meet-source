import { test, expect } from '@playwright/test';

test.describe('ProLead Meet Auth & Lobby', () => {
  test('unauthenticated root redirects to /login and supports registration', async ({ page }) => {
    await page.goto('/');
    await expect(page).toHaveURL(/\/login/);
    await expect(page.locator('form').getByRole('button', { name: 'Sign In' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Create Account' })).toBeVisible();
  });

  test('pre-join lobby renders without requiring console login', async ({ page }) => {
    await page.goto('/meet/pro-e2e-test');
    await expect(page).toHaveURL(/\/meet\/pro-e2e-test/);
  });
});
