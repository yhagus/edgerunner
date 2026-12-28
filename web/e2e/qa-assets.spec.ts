import type { Page } from '@playwright/test'
import { createProject } from './support/projects'
import { createChatStage } from './support/chats'
import { commitAgentTurn, createQaAsset, readQaAsset, updateQaAsset } from './support/qa-assets'
import { scriptRunner } from './support/runner'
import { expect, test } from './support/test'

function qaAssetsPath(projectId: string, query: Record<string, string> = {}): string {
  return `/projects/${projectId}/qa-assets?${new URLSearchParams(query)}`
}

function source(page: Page, path: string) {
  return page.getByRole('textbox', { name: `Source of ${path}` })
}

function editor(page: Page, path: string) {
  return page.getByRole('textbox', { name: `Content of ${path}` })
}

test('an engineer adds a file and edits it', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  const page = await signIn('qa_engineer', `/projects/${project.id}`)
  await page.getByRole('link', { name: 'QA Assets' }).click()

  await page.getByRole('link', { name: 'New file' }).click()
  await page.getByLabel('Path').fill('tests/api/orders.spec.ts')
  await page.getByRole('textbox', { name: 'Content of the new file' }).fill('const total = 1')
  await page.getByRole('button', { name: 'Create file' }).click()

  await expect(source(page, 'tests/api/orders.spec.ts')).toContainText('const total = 1')
  const tree = page.getByRole('tree', { name: 'Files' })
  await expect(tree.getByRole('treeitem', { name: 'orders.spec.ts' })).toBeVisible()

  await page.getByRole('link', { name: 'Edit' }).click()
  await editor(page, 'tests/api/orders.spec.ts').fill('const total = 2')
  await page.getByLabel('Describe the change').fill('Correct the total')
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Saved tests/api/orders.spec.ts', { exact: true })).toBeVisible()
  await page.reload()
  await expect(editor(page, 'tests/api/orders.spec.ts')).toContainText('const total = 2')

  await page.getByRole('link', { name: 'Close the editor' }).click()
  await expect(source(page, 'tests/api/orders.spec.ts')).toContainText('const total = 2')
})

test('an edit keeps Windows line endings', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  await createQaAsset(adminApi, project.id, 'fixtures/users.csv', 'id,name\r\n1,Ada\r\n')
  const page = await signIn(
    'qa_engineer',
    qaAssetsPath(project.id, { view: 'edit', path: 'fixtures/users.csv' }),
  )

  await editor(page, 'fixtures/users.csv').press('ControlOrMeta+End')
  await page.keyboard.type('2,Grace')
  await page.keyboard.press('Enter')
  // The tested browser calls itself Windows on every system.
  await page.keyboard.press('Control+s')

  await expect(page.getByText('Saved fixtures/users.csv', { exact: true })).toBeVisible()
  const { content } = await readQaAsset(adminApi, project.id, 'fixtures/users.csv')
  expect(content).toBe('id,name\r\n1,Ada\r\n2,Grace\r\n')
})

test('explains a path that a new file cannot have', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  await createQaAsset(adminApi, project.id, 'fixtures/users.json', '[]\n')
  const page = await signIn(
    'qa_engineer',
    qaAssetsPath(project.id, { view: 'new', path: 'fixtures' }),
  )
  const path = page.getByLabel('Path')
  await expect(path).toHaveValue('fixtures/')

  await path.fill('fixtures/users.json')
  await page.getByRole('button', { name: 'Create file' }).click()
  await expect(page.getByText('This path is taken')).toBeVisible()

  await path.fill('../secrets.txt')
  await page.getByRole('button', { name: 'Create file' }).click()
  await expect(page.getByText('Must be a relative path')).toBeVisible()
})

test('warns before leaving unsaved text', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  await createQaAsset(adminApi, project.id, 'notes.md', 'first\n')
  const page = await signIn(
    'qa_engineer',
    qaAssetsPath(project.id, { view: 'edit', path: 'notes.md' }),
  )
  await editor(page, 'notes.md').fill('second')

  await page.getByRole('link', { name: 'Close the editor' }).click()
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(editor(page, 'notes.md')).toContainText('second')
  await page.getByRole('link', { name: 'Close the editor' }).click()
  await page.getByRole('button', { name: 'Discard changes' }).click()

  await expect(source(page, 'notes.md')).toContainText('first')
})

test('keeps the text when somebody else changed the file', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  await createQaAsset(adminApi, project.id, 'scenarios/cart.md', 'original\n')
  const page = await signIn(
    'qa_engineer',
    qaAssetsPath(project.id, { view: 'edit', path: 'scenarios/cart.md' }),
  )
  await editor(page, 'scenarios/cart.md').fill('mine')
  await updateQaAsset(adminApi, project.id, 'scenarios/cart.md', 'theirs\n')

  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Somebody changed this file while you were editing it')).toBeVisible()
  await expect(editor(page, 'scenarios/cart.md')).toContainText('mine')
  await page.getByRole('button', { name: 'Save my text anyway' }).click()

  await expect(page.getByText('Saved scenarios/cart.md', { exact: true })).toBeVisible()
  expect((await readQaAsset(adminApi, project.id, 'scenarios/cart.md')).content).toBe('mine')
  await page.goto(qaAssetsPath(project.id, { view: 'commits', path: 'scenarios/cart.md' }))
  const commits = page.getByRole('list', { name: 'Commits' })
  await expect(commits.getByRole('listitem')).toHaveCount(3)
})

test('attributes commits to users, and to a Chat Thread for its creator', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = `Cover the checkout of ${chat.thread.id}`
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [{ write: { path: 'tests/browser/checkout.spec.ts', content: 'export {}\n' } }],
  })
  await chat.sendPrompt(prompt)
  await chat.waitUntilIdle()
  const page = await signIn('qa_engineer', qaAssetsPath(chat.project.id))

  await page.getByRole('link', { name: 'History', exact: true }).click()

  const attribution = `Quinn Engineer in Chat Thread ${chat.thread.id.slice(-8)}`
  const commits = page.getByRole('list', { name: 'Commits' }).getByRole('listitem')
  await expect(commits).toHaveCount(2)
  await expect(commits.first()).toContainText(attribution)
  await expect(commits.last()).toContainText('Administrator')
  await expect(commits.last()).not.toContainText('Chat Thread')
  await commits.first().getByRole('link', { name: 'Agent turn' }).click()
  await expect(page.getByRole('main')).toContainText(attribution)
})

test('shows what a commit changed and reverts it', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  await createQaAsset(adminApi, project.id, 'notes.md', 'good\n')
  await updateQaAsset(adminApi, project.id, 'notes.md', 'bad\n')
  const page = await signIn('qa_engineer', qaAssetsPath(project.id, { path: 'notes.md' }))

  await page.getByRole('link', { name: 'History of notes.md' }).click()
  await page.getByRole('link', { name: 'Update notes.md' }).click()
  const changes = page.getByRole('region', { name: 'notes.md', exact: true })
  await expect(changes).toContainText('good')
  await expect(changes).toContainText('bad')

  await page.getByRole('button', { name: 'Revert', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Revert' }).click()

  await expect(page.getByRole('heading', { name: 'Revert "Update notes.md"' })).toBeVisible()
  await expect(page.getByText('Quinn Engineer ·')).toBeVisible()
  await expect(page.getByText('Reverts commit')).toBeVisible()
  await page.goto(qaAssetsPath(project.id, { path: 'notes.md' }))
  await expect(source(page, 'notes.md')).toContainText('good')
})

test('deletes a file and brings it back', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  await createQaAsset(adminApi, project.id, 'old/notes.md', 'keep me\n')
  const page = await signIn('qa_engineer', qaAssetsPath(project.id, { path: 'old/notes.md' }))
  const folder = page.getByRole('tree', { name: 'Files' }).getByRole('treeitem', { name: 'old' })
  await expect(folder).toBeVisible()

  await page.getByRole('button', { name: 'Delete old/notes.md' }).click()
  await page.getByRole('button', { name: 'Delete file' }).click()
  await expect(page.getByText('Deleted old/notes.md', { exact: true })).toBeVisible()
  await expect(folder).toBeHidden()

  await page.goto(qaAssetsPath(project.id, { path: 'old/notes.md' }))
  await expect(page.getByText('old/notes.md is not in the latest version')).toBeVisible()
  await page.getByRole('link', { name: 'Open its history' }).click()
  const deletion = page.getByRole('listitem').filter({ hasText: 'Delete old/notes.md' })
  await deletion.getByRole('button', { name: /^Revert/ }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Revert' }).click()
  await page.getByRole('link', { name: 'View file old/notes.md' }).click()
  await expect(source(page, 'old/notes.md')).toContainText('keep me')
})

test('names the files that keep a commit from being reverted', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  await createQaAsset(adminApi, project.id, 'notes.md', 'first\n')
  const { commitSha } = await updateQaAsset(adminApi, project.id, 'notes.md', 'second\n')
  await updateQaAsset(adminApi, project.id, 'notes.md', 'third\n')
  const page = await signIn(
    'qa_engineer',
    qaAssetsPath(project.id, { view: 'commit', commit: commitSha }),
  )

  await page.getByRole('button', { name: 'Revert', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Revert' }).click()

  await expect(dialog.getByText('Later commits changed the same places')).toBeVisible()
  await expect(dialog.getByRole('listitem')).toHaveText(['notes.md'])
  expect((await readQaAsset(adminApi, project.id, 'notes.md')).content).toBe('third\n')
})

test('says when nothing is left to revert', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  await createQaAsset(adminApi, project.id, 'notes.md', 'first\n')
  const { commitSha } = await updateQaAsset(adminApi, project.id, 'notes.md', 'second\n')
  await updateQaAsset(adminApi, project.id, 'notes.md', 'first\n')
  const page = await signIn(
    'qa_engineer',
    qaAssetsPath(project.id, { view: 'commit', commit: commitSha }),
  )

  await page.getByRole('button', { name: 'Revert', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Revert' }).click()

  await expect(page.getByText('Nothing of this change is left')).toBeVisible()
})

test('a viewer reads files, history and diffs but changes nothing', async ({
  adminApi,
  signIn,
}) => {
  const project = await createProject(adminApi)
  const { commitSha } = await createQaAsset(adminApi, project.id, 'notes.md', 'text\n')
  const page = await signIn('viewer', qaAssetsPath(project.id, { path: 'notes.md' }))

  await expect(source(page, 'notes.md')).toContainText('text')
  await expect(page.getByRole('link', { name: 'History of notes.md' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'New file' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'Edit' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Delete notes.md' })).toHaveCount(0)

  await page.goto(qaAssetsPath(project.id, { view: 'commit', commit: commitSha }))
  await expect(page.getByRole('region', { name: 'notes.md', exact: true })).toContainText('text')
  await expect(page.getByRole('button', { name: 'Revert' })).toHaveCount(0)

  await page.goto(qaAssetsPath(project.id, { view: 'edit', path: 'notes.md' }))
  await expect(source(page, 'notes.md')).toContainText('text')
  await expect(editor(page, 'notes.md')).toHaveCount(0)
  await page.goto(qaAssetsPath(project.id, { view: 'new' }))
  await expect(page.getByText('Your role does not allow adding QA Assets')).toBeVisible()
})

test('an old version is read-only', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  const { commitSha } = await createQaAsset(adminApi, project.id, 'notes.md', 'before\n')
  await updateQaAsset(adminApi, project.id, 'notes.md', 'after\n')
  const page = await signIn(
    'qa_engineer',
    qaAssetsPath(project.id, { ref: commitSha, path: 'notes.md' }),
  )

  await expect(source(page, 'notes.md')).toContainText('before')
  await expect(page.getByRole('link', { name: 'Edit' })).toHaveCount(0)
  await page.getByRole('link', { name: 'Open the latest version' }).click()
  await expect(source(page, 'notes.md')).toContainText('after')
  await expect(page.getByRole('link', { name: 'Edit' })).toBeVisible()
})

test('offers to create a file again that was deleted during the edit', async ({
  adminApi,
  signIn,
}) => {
  const project = await createProject(adminApi)
  const { version } = await createQaAsset(adminApi, project.id, 'notes.md', 'original\n')
  const page = await signIn(
    'qa_engineer',
    qaAssetsPath(project.id, { view: 'edit', path: 'notes.md' }),
  )
  await editor(page, 'notes.md').fill('mine')
  const deleted = await adminApi.delete(`/api/v1/projects/${project.id}/qa-assets/file`, {
    params: { path: 'notes.md', version },
  })
  expect(deleted.status(), await deleted.text()).toBe(200)

  await page.getByRole('button', { name: 'Save' }).click()
  await page.getByRole('button', { name: 'Create the file again with my text' }).click()

  await expect(page.getByText('Saved notes.md', { exact: true })).toBeVisible()
  expect((await readQaAsset(adminApi, project.id, 'notes.md')).content).toBe('mine')
})

test('shows the latest version before deleting a file that changed', async ({
  adminApi,
  signIn,
}) => {
  const project = await createProject(adminApi)
  await createQaAsset(adminApi, project.id, 'notes.md', 'before\n')
  const page = await signIn('qa_engineer', qaAssetsPath(project.id, { path: 'notes.md' }))
  await expect(source(page, 'notes.md')).toContainText('before')
  await updateQaAsset(adminApi, project.id, 'notes.md', 'after\n')

  await page.getByRole('button', { name: 'Delete notes.md' }).click()
  await page.getByRole('button', { name: 'Delete file' }).click()

  await expect(page.getByText('Somebody changed this file since you opened it')).toBeVisible()
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(source(page, 'notes.md')).toContainText('after')
})

test('says when a Project has the most files possible', async ({ adminApi, signIn, stack }) => {
  const project = await createProject(adminApi)
  const mostFiles = 5_000
  await commitAgentTurn(stack.storage, project.id, {
    threadId: '01930000-0000-7000-8000-0000beefcafe',
    user: { id: '01930000-0000-7000-8000-000000000001', name: 'Ada Prompter' },
    message: 'Add many fixtures',
    files: Object.fromEntries(
      Array.from({ length: mostFiles }, (_, index) => [`fixtures/many/${index}.txt`, '']),
    ),
  })
  const page = await signIn('qa_engineer', qaAssetsPath(project.id, { view: 'new' }))

  await page.getByLabel('Path').fill('one-more.md')
  await page.getByRole('button', { name: 'Create file' }).click()

  await expect(page.getByText('This Project has the most QA Asset files possible')).toBeVisible()
})
