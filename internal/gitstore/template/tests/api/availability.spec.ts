// Scenario: scenarios/availability.md
import { expect, test } from '@playwright/test';

test('the API answers', { tag: '@smoke' }, async ({ request }) => {
  const response = await request.get('');
  expect(response.status()).toBeLessThan(500);
});
