import { randomUUID } from 'node:crypto'
import type { APIRequestContext, Page, Response } from '@playwright/test'
import { createAccount, logIn, newAccount } from './support/accounts'
import type { Account } from './support/accounts'
import { expect, test } from './support/test'

/** An Agent Profile belongs to one user, so every test edits that of a new one. */
function createEngineer(adminApi: APIRequestContext) {
  return createAccount(adminApi, newAccount('Endah Engineer'), 'qa_engineer')
}

/** Calls the Agent Profile API as the user, to arrange data. */
async function profileApi(request: APIRequestContext, account: Account) {
  const { accessToken } = await logIn(request, account)
  const headers = { Authorization: `Bearer ${accessToken}` }
  return {
    async create<Created>(path: string, data: object): Promise<Created> {
      const created = await request.post(`/api/v1/agent-profile/${path}`, { data, headers })
      expect(created.status(), await created.text()).toBe(201)
      return created.json()
    },
  }
}

/** Collects what the API answers from now on, to look for secrets in it. */
function recordAnswers(page: Page): () => Promise<string[]> {
  const responses: Response[] = []
  page.on('response', (response) => {
    if (response.url().includes('/api/')) responses.push(response)
  })
  // A page that has gone away takes the bodies of its answers with it.
  return () => Promise.all(responses.map((response) => response.text().catch(() => '')))
}

test('keeps extra instructions', async ({ adminApi, signIn }) => {
  const page = await signIn(await createEngineer(adminApi))
  await page.getByRole('link', { name: 'Agent Profile' }).click()
  const editor = page.getByRole('textbox', { name: 'Extra instructions' })
  await editor.fill('Always check the empty state first.')
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Saved your instructions', { exact: true })).toBeVisible()

  await page.reload()
  await expect(editor).toHaveText('Always check the empty state first.')
})

test('warns before unsaved instructions are lost', async ({ adminApi, signIn }) => {
  const page = await signIn(await createEngineer(adminApi), '/account/agent-profile')
  const editor = page.getByRole('textbox', { name: 'Extra instructions' })
  await editor.fill('Half a thought')
  await page.getByRole('link', { name: 'Skills' }).click()
  const warning = page.getByRole('dialog', { name: 'Discard unsaved changes?' })
  await warning.getByRole('button', { name: 'Cancel' }).click()
  await expect(editor).toHaveText('Half a thought')

  const reloadWarning = page.waitForEvent('dialog')
  const reload = page.reload()
  const dialog = await reloadWarning
  expect(dialog.type()).toBe('beforeunload')
  await dialog.accept()
  await reload

  await editor.fill('Another thought')
  await page.getByRole('link', { name: 'Skills' }).click()
  await warning.getByRole('button', { name: 'Discard changes' }).click()
  await expect(page).toHaveURL('/account/agent-profile/skills')
})

test('writes, renames, switches off and deletes a Skill', async ({ adminApi, signIn }) => {
  const page = await signIn(await createEngineer(adminApi), '/account/agent-profile/skills')
  await page.getByRole('link', { name: 'Create Skill' }).first().click()
  await page.getByLabel('Name').fill('triage')
  const editor = page.getByRole('textbox', { name: 'SKILL.md' })
  await editor.fill('---\nhooks: {}\n---\n\nSort bugs by impact.')
  await page.getByRole('button', { name: 'Create Skill' }).click()
  await expect(page.getByText('These frontmatter fields are not allowed: hooks')).toBeVisible()
  await editor.fill('---\ndescription: Sorts bugs\n---\n\nSort bugs by impact.')
  await page.getByRole('button', { name: 'Create Skill' }).click()

  await page.getByRole('link', { name: 'triage' }).click()
  await expect(editor).toContainText('Sort bugs by impact.')
  await page.getByLabel('Name').fill('bug-triage')
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('heading', { name: 'bug-triage' })).toBeVisible()
  await page.getByRole('link', { name: 'All Skills' }).click()

  const enabled = page.getByRole('switch', { name: 'Use bug-triage' })
  await enabled.click()
  await expect(enabled).not.toBeChecked()
  await page.reload()
  await expect(enabled).not.toBeChecked()

  await page.getByRole('button', { name: 'Delete bug-triage' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByText('You have no Skills yet')).toBeVisible()
})

test('warns before an unsaved Skill is lost', async ({ adminApi, request, signIn }) => {
  const engineer = await createEngineer(adminApi)
  const api = await profileApi(request, engineer)
  await api.create('skills', { name: 'triage', content: 'Sort bugs.' })
  const page = await signIn(engineer, '/account/agent-profile/skills')
  await page.getByRole('link', { name: 'triage' }).click()
  const editor = page.getByRole('textbox', { name: 'SKILL.md' })
  await editor.fill('Sort bugs by impact.')
  await page.goBack()

  const warning = page.getByRole('dialog', { name: 'Discard unsaved changes?' })
  await warning.getByRole('button', { name: 'Cancel' }).click()
  await expect(editor).toHaveText('Sort bugs by impact.')
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Saved triage', { exact: true })).toBeVisible()
  await page.goBack()
  await page.getByRole('link', { name: 'triage' }).click()
  await expect(editor).toHaveText('Sort bugs by impact.')
})

test('never shows the header values of a Remote MCP server again', async ({ adminApi, signIn }) => {
  const secret = `Bearer ${randomUUID()}`
  const page = await signIn(
    await createEngineer(adminApi),
    '/account/agent-profile/remote-mcp-servers',
  )
  const answers = recordAnswers(page)
  await page.getByRole('button', { name: 'Add server' }).click()
  const form = page.getByRole('dialog', { name: 'Add Remote MCP server' })
  await form.getByLabel('Name', { exact: true }).fill('issues')
  await form.getByLabel('URL').fill('https://mcp.example.com/v1')
  await form.getByRole('radio', { name: 'SSE' }).check()
  await form.getByRole('button', { name: 'Add header' }).click()
  await form.getByLabel('Name of header 1').fill('Authorization')
  await form.getByLabel('Value of header 1').fill(secret)
  await form.getByRole('button', { name: 'Add server' }).click()

  const row = page.getByRole('row').filter({ hasText: 'https://mcp.example.com/v1' })
  await expect(row).toContainText('SSE')
  await expect(row).toContainText('Authorization')
  await page.reload()
  await page.getByRole('button', { name: 'Edit issues' }).click()
  const edit = page.getByRole('dialog', { name: 'Edit issues' })
  await expect(edit.getByRole('listitem')).toHaveText(/Authorization\s*Value saved/)
  await expect(edit.getByLabel(/^Value of header/)).toHaveCount(0)
  await edit.getByRole('button', { name: 'Replace headers' }).click()
  await expect(edit.getByLabel('Value of header 1')).toHaveValue('')
  expect((await answers()).join('\n')).toContain('Authorization')
  expect((await answers()).join('\n')).not.toContain(secret)
})

test('asks for the headers again when the URL of a server changes', async ({
  adminApi,
  request,
  signIn,
}) => {
  const engineer = await createEngineer(adminApi)
  const api = await profileApi(request, engineer)
  await api.create('remote-mcp-servers', {
    name: 'issues',
    transport: 'http',
    url: 'https://old.example.com/mcp',
    headers: [
      { name: 'Authorization', value: 'Bearer old' },
      { name: 'X-Team', value: 'qa' },
    ],
  })
  const page = await signIn(engineer, '/account/agent-profile/remote-mcp-servers')
  await page.getByRole('button', { name: 'Edit issues' }).click()
  const form = page.getByRole('dialog', { name: 'Edit issues' })
  await form.getByLabel('Name', { exact: true }).fill('tickets')
  await form.getByLabel('URL').fill('https://new.example.com/mcp')
  await expect(form.getByText('Enter the headers again')).toBeVisible()
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form.getByText('Enter a value')).toHaveCount(2)

  await form.getByRole('button', { name: 'Remove header 2' }).click()
  await form.getByLabel('Value of header 1').fill('Bearer new')
  await form.getByRole('button', { name: 'Save' }).click()

  const row = page.getByRole('row').filter({ hasText: 'tickets' })
  await expect(row).toContainText('https://new.example.com/mcp')
  await expect(row).toContainText('Authorization')
  await expect(row).not.toContainText('X-Team')
})

test('keeps saved headers while other values of a server change', async ({
  adminApi,
  request,
  signIn,
}) => {
  const engineer = await createEngineer(adminApi)
  const api = await profileApi(request, engineer)
  await api.create('remote-mcp-servers', {
    name: 'issues',
    transport: 'http',
    url: 'https://mcp.example.com/v1',
    headers: [{ name: 'Authorization', value: 'Bearer kept' }],
  })
  const page = await signIn(engineer, '/account/agent-profile/remote-mcp-servers')
  await page.getByRole('button', { name: 'Edit issues' }).click()
  const form = page.getByRole('dialog', { name: 'Edit issues' })
  await form.getByLabel('Name', { exact: true }).fill('tickets')
  await form.getByRole('button', { name: 'Save' }).click()

  const row = page.getByRole('row').filter({ hasText: 'tickets' })
  await expect(row).toContainText('Authorization')
  await row.getByRole('switch', { name: 'Use tickets' }).click()
  await expect(row.getByRole('switch')).not.toBeChecked()
  await page.getByRole('button', { name: 'Delete tickets' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByText('You have no Remote MCP servers yet')).toBeVisible()
})

test('has no Agent Profile for a viewer', async ({ signIn }) => {
  const page = await signIn('viewer')
  await expect(page.getByRole('link', { name: 'Login Sessions' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Agent Profile' })).toHaveCount(0)

  await page.goto('/account/agent-profile/skills')
  await expect(page.getByText('You do not have access to this page')).toBeVisible()
})
