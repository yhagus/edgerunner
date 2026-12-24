// Scenario: scenarios/availability.md
import { expect, test } from '@playwright/test';

test('the web application opens', { tag: '@smoke' }, async ({ page }) => {
  const response = await page.goto('');
  expect(response?.status()).toBeLessThan(400);
});
