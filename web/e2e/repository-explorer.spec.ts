import type { APIRequestContext, Page } from '@playwright/test'
import type { GitRemote } from './support/git-remote'
import { createProject, createSyncedRepository } from './support/projects'
import { expect, test } from './support/test'

/** Creates a Project with one synced repository. `query` opens a place in its explorer. */
async function trackRepository(adminApi: APIRequestContext, remote: GitRemote) {
  const project = await createProject(adminApi)
  const repository = await createSyncedRepository(adminApi, project.id, remote.url)
  const explorerPath = (query: Record<string, string> = {}) =>
    `/projects/${project.id}/explorer?${new URLSearchParams({ repo: repository.id, ...query })}`
  return { project, repository, explorerPath }
}

/** A file with one numbered statement per line. */
function numberedLines(count: number): string {
  return Array.from({ length: count }, (_, index) => `const line${index + 1} = 0\n`).join('')
}

function source(page: Page, path: string) {
  return page.getByRole('textbox', { name: `Source of ${path}` })
}

test('a viewer browses the tree and reads a file', async ({ adminApi, newGitRemote, signIn }) => {
  const { project } = await trackRepository(adminApi, await newGitRemote())
  const page = await signIn('viewer', `/projects/${project.id}`)
  await page.getByRole('link', { name: 'Repository Explorer' }).click()

  const tree = page.getByRole('tree', { name: 'Files' })
  await expect(tree.getByRole('treeitem')).toHaveText(['src', 'README.md'])
  await tree.getByRole('treeitem', { name: 'src' }).click()
  await tree.getByRole('treeitem', { name: 'cart.ts' }).click()

  await expect(source(page, 'src/cart.ts')).toContainText('export const items: string[] = []')
  await expect(page).toHaveURL(/path=src\/cart\.ts/)
  await page.goBack()
  await expect(page.getByRole('list', { name: 'Contents of the root directory' })).toBeVisible()
})

test('opens a link at its lines and links to other lines', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const remote = await newGitRemote()
  await remote.commit('main', { 'src/deep/long.ts': numberedLines(2_000) })
  const { explorerPath } = await trackRepository(adminApi, remote)
  const page = await signIn(
    'viewer',
    explorerPath({ ref: 'main', path: 'src/deep/long.ts', line: '1500-1502' }),
  )

  const code = source(page, 'src/deep/long.ts')
  await expect(code.getByText('const line1501 = 0')).toBeInViewport()
  const linkedLines = code.locator('[aria-current="location"]')
  await expect(linkedLines).toHaveText([
    'const line1500 = 0',
    'const line1501 = 0',
    'const line1502 = 0',
  ])
  await expect(page.getByRole('treeitem', { name: 'long.ts' })).toBeInViewport()

  await page.getByText('1503', { exact: true }).click()
  await expect(page).toHaveURL(/line=1503$/)
  await page.getByText('1505', { exact: true }).click({ modifiers: ['Shift'] })
  await expect(page).toHaveURL(/line=1503-1505$/)
  await expect(linkedLines).toHaveCount(3)
})
