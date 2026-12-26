import type { APIRequestContext, Page } from '@playwright/test'
import { createEmptyGitRemote } from './support/git-remote'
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
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  const open = page.getByRole('button', { name: 'Explorer', exact: true })
  await open.click()
  await expect(page.getByRole('complementary', { name: 'Explorer' })).toBeVisible()

  const tree = page.getByRole('tree', { name: 'Files' })
  await expect(tree.getByRole('treeitem')).toHaveText(['src', 'README.md'])
  const rootListing = page.getByRole('list', { name: 'Contents of the root directory' })
  await expect(rootListing).toHaveCount(0)
  await tree.getByRole('treeitem', { name: 'src' }).click()
  await tree.getByRole('treeitem', { name: 'cart.ts' }).click()

  await expect(source(page, 'src/cart.ts')).toContainText('export const items: string[] = []')
  await expect(page).toHaveURL(/path=src\/cart\.ts/)
  await page.keyboard.press('Escape')
  await expect(source(page, 'src/cart.ts')).toBeHidden()
  await tree.getByRole('treeitem', { name: 'cart.ts' }).click()
  await expect(source(page, 'src/cart.ts')).toBeVisible()
  await page.getByRole('link', { name: 'Expand Explorer' }).click()
  await expect(page).toHaveURL(/\/explorer\?/)
  await expect(source(page, 'src/cart.ts')).toBeVisible()
  await page.goBack()
  await expect(page.getByRole('button', { name: 'Close Explorer' })).toBeVisible()
  await page.goBack()
  await expect(source(page, 'src/cart.ts')).toBeHidden()
  await expect(tree).toBeVisible()
  await expect(rootListing).toHaveCount(0)
  await page.getByRole('button', { name: 'Close Explorer' }).click()
  await open.click()
  await expect(tree.getByRole('treeitem')).toHaveText(['src', 'README.md'])
  expect(errors).toEqual([])
})

test('minimizing Explorer returns the current file to the original workspace', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const { project } = await trackRepository(adminApi, await newGitRemote())
  const path = `/projects/${project.id}/chat`
  const page = await signIn('qa_engineer', path)
  await page.getByRole('button', { name: 'Explorer', exact: true }).click()
  await page.getByRole('link', { name: 'Expand Explorer' }).click()
  await page.getByRole('treeitem', { name: 'src' }).click()
  await page.getByRole('treeitem', { name: 'cart.ts' }).click()
  await expect(source(page, 'src/cart.ts')).toBeVisible()
  await page.getByRole('link', { name: 'Minimize Explorer' }).click()
  await expect(page).toHaveURL((url) => url.pathname === path)
  await expect(page.getByRole('complementary', { name: 'Explorer' })).toBeVisible()
  await expect(source(page, 'src/cart.ts')).toBeVisible()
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

function changesOf(page: Page, path: string) {
  return page.getByRole('region', { name: path, exact: true })
}

test('opens a commit from the history and shows its diff unified or split', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const remote = await newGitRemote()
  await remote.commit('main', { 'src/cart.ts': 'export const items = [1]\nexport const max = 9\n' })
  const { explorerPath } = await trackRepository(adminApi, remote)
  const page = await signIn('viewer', explorerPath({ ref: 'main' }))

  await page.getByRole('link', { name: 'Commits' }).click()
  const commits = page.getByRole('list', { name: 'Commits' })
  await expect(commits.getByRole('listitem')).toHaveCount(2)
  await commits.getByRole('link', { name: 'Change src/cart.ts', exact: true }).click()

  await expect(page.getByRole('heading', { name: 'Change src/cart.ts' })).toBeVisible()
  const changes = changesOf(page, 'src/cart.ts')
  const unified = changes.getByRole('textbox', { name: 'Changes in src/cart.ts' })
  await expect(unified.getByRole('img', { name: 'Deleted' })).toHaveCount(1)
  await expect(unified.getByRole('img', { name: 'Added' })).toHaveCount(2)

  await page.getByRole('radio', { name: 'Split' }).click()
  const before = changes.getByRole('textbox', { name: 'src/cart.ts before' })
  const after = changes.getByRole('textbox', { name: 'src/cart.ts after' })
  await expect(before).toContainText('export const items: string[] = []')
  await expect(before).not.toContainText('max')
  await expect(after).toContainText('export const max = 9')
  // The choice stays for the next diff.
  await page.reload()
  await expect(after).toBeVisible()
})

test('shows the history of one file', async ({ adminApi, newGitRemote, signIn }) => {
  const remote = await newGitRemote()
  await remote.commit('main', { 'docs/guide.md': '# Guide\n' })
  await remote.commit('main', { 'src/cart.ts': 'export const items = [1]\n' })
  const { explorerPath } = await trackRepository(adminApi, remote)
  const page = await signIn('viewer', explorerPath({ ref: 'main', path: 'src/cart.ts' }))

  await page.getByRole('link', { name: 'History' }).click()

  const commits = page.getByRole('list', { name: 'Commits' })
  await expect(commits.getByRole('listitem')).toHaveCount(2)
  await expect(commits).not.toContainText('docs/guide.md')
  await page.getByRole('button', { name: 'Show all files' }).click()
  await expect(commits.getByRole('listitem')).toHaveCount(3)
})

test('compares two branches', async ({ adminApi, newGitRemote, signIn }) => {
  const remote = await newGitRemote()
  await remote.commit('main', { 'NEWS.md': 'Only on main\n' })
  const { explorerPath } = await trackRepository(adminApi, remote)
  const page = await signIn('viewer', explorerPath({ ref: 'feature/login' }))

  await page.getByRole('link', { name: 'Compare' }).click()

  // What main got after they diverged is no change of the feature branch.
  await expect(changesOf(page, 'src/login.ts')).toContainText('export const signedIn = false')
  await expect(changesOf(page, 'src/checkout.ts')).toBeVisible()
  await expect(page.getByText('NEWS.md')).toHaveCount(0)

  await page.getByRole('button', { name: 'Base: main' }).click()
  await page.getByRole('option', { name: 'staging' }).click()
  await expect(page).toHaveURL(/base=staging/)
  await expect(changesOf(page, 'src/login.ts')).toBeVisible()
  await expect(changesOf(page, 'src/checkout.ts')).toHaveCount(0)

  await page.goBack()
  await expect(changesOf(page, 'src/checkout.ts')).toBeVisible()
})

test('switches branches without affecting another user', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const remote = await newGitRemote()
  await remote.commit('staging', { 'src/cart.ts': 'export const items = "staging"\n' })
  await remote.commit('main', { 'src/cart.ts': 'export const items = "main"\n' })
  await remote.tag('v1.0')
  await remote.commit('main', { 'src/cart.ts': 'export const items = "newest"\n' })
  const { explorerPath } = await trackRepository(adminApi, remote)
  const [viewer, engineer] = await Promise.all([
    signIn('viewer', explorerPath({ path: 'src/cart.ts' })),
    signIn('qa_engineer', explorerPath({ path: 'src/cart.ts' })),
  ])
  await expect(source(engineer, 'src/cart.ts')).toContainText('"newest"')

  await viewer.getByRole('button', { name: 'Branch or tag: main' }).click()
  await viewer.getByPlaceholder('Find a branch or tag').fill('stag')
  await viewer.getByRole('option', { name: 'staging' }).click()
  await expect(source(viewer, 'src/cart.ts')).toContainText('"staging"')
  await engineer.reload()
  await expect(source(engineer, 'src/cart.ts')).toContainText('"newest"')

  await viewer.getByRole('button', { name: 'Branch or tag: staging' }).click()
  await viewer.getByRole('option', { name: 'v1.0' }).click()
  await expect(source(viewer, 'src/cart.ts')).toContainText('"main"')
  await viewer.goBack()
  await expect(source(viewer, 'src/cart.ts')).toContainText('"staging"')
})

test('asks the API to search when it did not list every branch', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const { explorerPath } = await trackRepository(adminApi, await newGitRemote())
  const page = await signIn('viewer')
  // A repository with more branches than the API lists would take minutes to create.
  await page.route('**/branches?search=', (route) =>
    route.fulfill({ json: { items: [], truncated: true } }),
  )
  await page.goto(explorerPath())

  await page.getByRole('button', { name: 'Branch or tag: main' }).click()
  await expect(page.getByText('Not all are listed')).toBeVisible()
  await page.getByPlaceholder('Find a branch or tag').fill('login')
  await page.getByRole('option', { name: 'feature/login' }).click()

  await expect(page).toHaveURL(/ref=feature\/login/)
})

test('a permanent link keeps showing the same code', async ({ adminApi, newGitRemote, signIn }) => {
  const remote = await newGitRemote()
  const commit = await remote.commit('main', { 'src/cart.ts': 'first\nsecond\n' })
  const { explorerPath } = await trackRepository(adminApi, remote)
  const page = await signIn('viewer', explorerPath({ path: 'src/cart.ts', line: '2' }))
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])

  await page.getByRole('button', { name: 'Copy permanent link' }).click()

  await expect(page.getByText('Copied the permanent link', { exact: true })).toBeVisible()
  const link = new URL(await page.evaluate(() => navigator.clipboard.readText()))
  expect(Object.fromEntries(link.searchParams)).toMatchObject({
    ref: commit,
    path: 'src/cart.ts',
    line: '2',
  })
  await page.goto(link.href)
  await expect(source(page, 'src/cart.ts').locator('[aria-current="location"]')).toHaveText(
    'second',
  )
})

test('explains links that lead nowhere', async ({ adminApi, newGitRemote, signIn }) => {
  const { explorerPath } = await trackRepository(adminApi, await newGitRemote())
  const page = await signIn('viewer', explorerPath({ ref: 'deleted/branch' }))
  await expect(page.getByText('deleted/branch is not in this repository')).toBeVisible()
  await page.getByRole('link', { name: 'Open the default branch' }).click()
  await expect(page.getByRole('tree', { name: 'Files' })).toBeVisible()

  const goneCommit = '4f2a91c04f2a91c04f2a91c04f2a91c04f2a91c0'
  await page.goto(explorerPath({ view: 'commit', commit: goneCommit }))
  await expect(page.getByText('Commit 4f2a91c0 is not in this repository')).toBeVisible()

  await page.goto(explorerPath({ ref: 'main', path: 'src/login.ts' }))
  await expect(page.getByText('src/login.ts is not in main')).toBeVisible()

  await page.goto(explorerPath({ path: '../../../../etc/passwd' }))
  await expect(page.getByText('This is not a path inside the repository')).toBeVisible()

  await page.goto(explorerPath({ path: 'README.md', line: '40' }))
  await expect(page.getByText('This version of the file has no line 40')).toBeVisible()

  await page.goto(explorerPath({ repo: '0b8f6a52-6b0e-4a53-8f3f-3f0f2f1f9a11' }))
  await expect(page.getByText('This Tracked Repository is not in the Project')).toBeVisible()
})

test('explains a repository without commits', async ({ adminApi, signIn, stack }) => {
  const project = await createProject(adminApi)
  const remote = await createEmptyGitRemote(stack.storage)
  const path = `/api/v1/projects/${project.id}/tracked-repositories`
  const created = await adminApi.post(path, { data: { name: 'Empty', remoteUrl: remote.url } })
  expect(created.status(), await created.text()).toBe(201)

  const page = await signIn('viewer', `/projects/${project.id}/explorer`)

  await expect(page.getByText('The remote repository has no commits yet')).toBeVisible()
})

test('shows markup as text and loads nothing it refers to', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const markup = '<img src="https://tracker.test/pixel.png" onerror="document.title = \'hacked\'">'
  const remote = await newGitRemote()
  await remote.commit('main', { 'page.html': `${markup}\n`, 'notes.md': `${markup}\n` })
  const commit = await remote.commit('main', { 'page.html': `${markup}\n${markup}\n` })
  const { explorerPath } = await trackRepository(adminApi, remote)
  const page = await signIn('viewer')
  const foreignRequests: string[] = []
  page.on('request', (request) => {
    if (request.url().includes('tracker.test')) foreignRequests.push(request.url())
  })

  await page.goto(explorerPath({ path: 'page.html' }))
  await expect(source(page, 'page.html')).toContainText(markup)
  await page.goto(explorerPath({ path: 'notes.md' }))
  await expect(source(page, 'notes.md')).toContainText(markup)
  await page.goto(explorerPath({ view: 'commit', commit }))
  await expect(changesOf(page, 'page.html')).toContainText(markup)

  expect(foreignRequests).toEqual([])
  await expect(page).not.toHaveTitle('hacked')
})

test('says what it cannot show of binary and large files', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const remote = await newGitRemote()
  const commit = await remote.commit('main', {
    'logo.png': Uint8Array.from([0x89, 0x50, 0x4e, 0x47, 0, 1, 2, 3]),
    'data/large.ts': numberedLines(80_000),
    'src/generated.ts': numberedLines(3_000),
  })
  const { explorerPath } = await trackRepository(adminApi, remote)
  const page = await signIn('viewer', explorerPath({ path: 'logo.png' }))
  await expect(page.getByText('This is a binary file')).toBeVisible()

  await page.goto(explorerPath({ path: 'data/large.ts' }))
  await expect(page.getByText(/This file has 1\.\d MB\. Only its first \d+ lines/)).toBeVisible()
  await expect(source(page, 'data/large.ts')).toContainText('const line1 = 0')

  await page.goto(explorerPath({ view: 'commit', commit, path: 'src' }))
  await expect(changesOf(page, 'src/generated.ts')).toContainText('const line1 = 0')

  await page.goto(explorerPath({ view: 'commit', commit }))
  await expect(changesOf(page, 'logo.png')).toContainText('A binary file')
  const generated = changesOf(page, 'src/generated.ts')
  await generated.getByRole('button', { name: 'Load more changes of src/generated.ts' }).click()
  await expect(generated.getByText('Not all changes of this file are shown')).toBeHidden()
})

test('keeps a draft while exploring code and managing repositories on a phone', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const { project, repository } = await trackRepository(adminApi, await newGitRemote())
  const path = `/projects/${project.id}/chat`
  const page = await signIn('qa_engineer', path)
  await page.setViewportSize({ width: 390, height: 844 })
  const prompt = page.getByRole('textbox', { name: 'Prompt' })
  const fileRequests: string[] = []
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.pathname.endsWith('/file')) fileRequests.push(url.searchParams.get('path') ?? '')
  })
  await prompt.fill('Review this file')
  await page.getByRole('button', { name: 'Explorer', exact: true }).click()
  const explorer = page.getByRole('dialog', { name: 'Explorer' })
  await explorer.getByRole('treeitem', { name: 'src', exact: true }).click()
  await explorer.getByRole('treeitem', { name: 'cart.ts' }).click()
  await expect(source(page, 'src/cart.ts')).toBeVisible()
  expect(fileRequests).not.toContain('src')
  await explorer.getByRole('button', { name: 'Remote Repository' }).click()
  const modal = page.getByRole('dialog', { name: 'Remote Repository', exact: true })
  await expect(modal.getByRole('listitem', { name: repository.name })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(modal).toBeHidden()
  await expect(source(page, 'src/cart.ts')).toBeVisible()
  await explorer.getByRole('button', { name: 'Close file' }).click()
  await explorer.getByRole('treeitem', { name: 'cart.ts' }).click()
  await expect(source(page, 'src/cart.ts')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(explorer.getByRole('tree', { name: 'Files' })).toBeVisible()
  await explorer.getByRole('button', { name: 'Close Explorer' }).click()
  await expect(page).toHaveURL(path)
  await expect(prompt).toHaveValue('Review this file')
})

test('resizes Explorer and remembers its width without covering the chat', async ({
  adminApi,
  signIn,
}) => {
  const project = await createProject(adminApi)
  const page = await signIn('qa_engineer', `/projects/${project.id}/chat`)
  const toggle = page.getByRole('button', { name: 'Explorer', exact: true })
  await toggle.click()
  const panel = page.getByRole('complementary', { name: 'Explorer' })
  await expect(panel.getByText('No repositories yet')).toBeVisible()
  const handle = panel.getByRole('separator', { name: 'Resize Explorer' })
  const start = await handle.boundingBox()
  if (!start) throw new Error('Explorer divider is missing')
  const width = () => panel.evaluate((element) => element.getBoundingClientRect().width)
  const initial = await width()
  await page.mouse.move(start.x + start.width / 2, start.y + start.height / 2)
  await page.mouse.down()
  await page.mouse.move(start.x + start.width / 2 + 120, start.y + start.height / 2, { steps: 6 })
  await page.mouse.up()
  await expect.poll(width).toBe(initial - 120)
  await panel.getByRole('button', { name: 'Close Explorer' }).click()
  await toggle.click()
  await expect.poll(width).toBe(initial - 120)
  await handle.press('ArrowLeft')
  await expect.poll(width).toBe(initial - 96)
  await handle.press('End')
  await expect(page.getByRole('main')).toHaveCSS('width', '400px')
  await handle.dblclick()
  await expect.poll(width).toBe(initial)
})
