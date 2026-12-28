import { randomUUID } from 'node:crypto'
import type { APIRequestContext, Page } from '@playwright/test'
import { createAccount, newAccount } from './support/accounts'
import { createSharedAuthProfile } from './support/chats'
import { createGitCredential } from './support/git-credentials'
import { createCatalogEntry } from './support/mcp-catalog'
import { createQaFinding } from './support/qa-findings'
import { createRunPreset } from './support/scheduled-runs'
import { launchControllableRun, saveAuthState } from './support/takeovers'
import { expect, test } from './support/test'

test.use({ viewport: { width: 390, height: 844 } })

/** Every part of the table is in sight, without scrolling to the side. */
async function expectTableToFit(page: Page, path: string, name: string) {
  await page.goto(path)
  const table = page.getByRole('table', { name })
  await expect(table.getByRole('row').nth(1)).toBeVisible()
  // The frame around it scrolls when the table is wider.
  const hidden = await table.evaluate(({ parentElement }) =>
    parentElement ? parentElement.scrollWidth - parentElement.clientWidth : Infinity,
  )
  expect.soft(hidden, `hidden pixels of ${name}`).toBe(0)
}

async function create(api: APIRequestContext, path: string, data: Record<string, unknown>) {
  const created = await api.post(path, { data })
  expect(created.status(), await created.text()).toBe(201)
}

test('shows the tables of a Project in full on a phone', async ({ adminApi, signIn, stack }) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory)
  const state = await saveAuthState(adminApi, live.run, 'Administrator of the shop, with SSO')
  await createRunPreset(adminApi, live.environment, {
    name: 'Nightly regression of the shop',
    authStateId: state.id,
  })
  await createQaFinding(adminApi, live.project.id)
  const environment = `/projects/${live.project.id}/environments/${live.environment.id}`
  await create(
    adminApi,
    `/api/v1/projects/${live.project.id}/target-environments/${live.environment.id}/secrets`,
    {
      key: 'QA_ADMINISTRATOR_PASSWORD',
      value: 'e2e-only-secret',
    },
  )
  const page = await signIn('admin')

  await expectTableToFit(page, environment, 'Browser Auth States')
  const row = page.getByRole('row').filter({ hasText: state.label })
  await expect.soft(row).toContainText('Used by Nightly regression of the shop')
  await expectTableToFit(page, environment, 'Environment Secrets')
  await expectTableToFit(page, live.path, 'Test Runs')
  await expectTableToFit(page, `/projects/${live.project.id}/qa-findings`, 'QA Findings')
  await page.goto('/projects')
  const projects = page.getByRole('list', { name: 'Projects' })
  await expect(projects.getByRole('listitem').first()).toBeVisible()
  const hidden = await projects.evaluate((list) => list.scrollWidth - list.clientWidth)
  expect.soft(hidden, 'hidden pixels of Projects').toBe(0)
  await live.signal('acted')
  await live.signal('over')
})

test('shows the tables of accounts and settings in full on a phone', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const account = await createAccount(adminApi, newAccount('Quality Assurance Lead'), 'admin')
  const ownApi = await apiAs(account)
  await create(ownApi, '/api/v1/agent-profile/remote-mcp-servers', {
    name: `tracker-${randomUUID().slice(0, 8)}`,
    transport: 'http',
    url: 'https://mcp.issue-tracker.example.com/v1/projects/acme/mcp',
  })
  await create(ownApi, '/api/v1/agent-profile/skills', {
    name: 'check-the-accessibility-of-a-page',
    content:
      '---\nname: check-the-accessibility-of-a-page\ndescription: Checks a page\n---\nCheck it.',
  })
  await createSharedAuthProfile(adminApi)
  await createGitCredential(adminApi)
  await createCatalogEntry(adminApi, {
    name: `browser-automation-${randomUUID().slice(0, 8)}`,
    description: 'Drives a browser for the agent',
  })
  const page = await signIn(account)

  await expectTableToFit(page, '/admin/users', 'Users')
  await expectTableToFit(page, '/admin/auth-profiles', 'Shared Auth Profiles')
  await expectTableToFit(page, '/admin/mcp-catalog', 'MCP Catalog')
  await expectTableToFit(page, '/admin/git-credentials', 'Git Credentials')
  await expectTableToFit(page, '/account/agent-profile/remote-mcp-servers', 'Remote MCP servers')
  await expectTableToFit(page, '/account/agent-profile/skills', 'Your Skills')
  await expectTableToFit(page, '/account/sessions', 'Your Login Sessions')
})
