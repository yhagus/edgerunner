import { defineConfig, devices } from '@playwright/test';

// The platform sets both to the addresses of the chosen Target Environment.
const { WEB_BASE_URL, API_BASE_URL } = process.env;

export default defineConfig({
  forbidOnly: true,
  fullyParallel: true,
  use: {
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
  },
  projects: [
    {
      name: 'browser',
      testDir: 'tests/browser',
      use: { ...devices['Desktop Chrome'], baseURL: WEB_BASE_URL },
    },
    {
      // Never use the page, context or browser fixture here: each of them
      // starts a browser.
      name: 'api',
      testDir: 'tests/api',
      use: { baseURL: API_BASE_URL },
    },
  ],
});
