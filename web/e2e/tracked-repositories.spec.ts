import type { APIRequestContext, Page } from '@playwright/test'
import { createGitCredential, newPrivateKey } from './support/git-credentials'
import { createPrivateProject, createProject, createSyncedRepository } from './support/projects'
import { startStalledHost } from './support/stalled-host'
import type { StalledHost } from './support/stalled-host'
import { expect, test } from './support/test'

function repositoryItem(page: Page, name: string) {
  return page.getByRole('listitem', { name })
}

async function chooseAction(page: Page, name: string, action: string) {
  await page.getByRole('button', { name: `Actions for ${name}` }).click()
  await page.getByRole('menuitem', { name: action }).click()
}

/** Registers a repository called Slow, whose sync lasts until the host hangs up. */
async function trackSlowRepository(
  adminApi: APIRequestContext,
  projectId: string,
  { address }: StalledHost,
) {
  const key = await createGitCredential(adminApi, { kind: 'ssh_key', secret: newPrivateKey() })
  const remoteUrl = `ssh://git@${address}/shop.git`
  const data = { name: 'Slow', remoteUrl, gitCredentialId: key.id }
  const created = await adminApi.post(`/api/v1/projects/${projectId}/tracked-repositories`, {
    data,
  })
  expect(created.status(), await created.text()).toBe(201)
}

/**
 * Returns a function that lets a minute pass on the page and tells how often
 * it asked for the path. Needs `page.clock.install()`.
 */
function countRequests(page: Page, path: string): () => Promise<number> {
  let count = 0
  page.on('request', (request) => {
    if (request.url().endsWith(path)) count++
  })
  return async () => {
    const countBefore = count
    await page.clock.runFor('01:00')
    return count - countBefore
  }
}

async function registerRepository(page: Page, name: string, remoteUrl: string) {
  await page.getByRole('button', { name: 'Register repository' }).first().click()
  const form = page.getByRole('dialog', { name: 'Register Remote Repository' })
  await form.getByLabel('Name').fill(name)
  await form.getByLabel('Remote URL').fill(remoteUrl)
  await form.getByRole('button', { name: 'Register' }).click()
  await expect(form).toBeHidden()
}

test('registers two repositories and follows their first sync', async ({
  engineerApi,
  newGitRemote,
  signIn,
}) => {
  const { id } = await createPrivateProject(engineerApi)
  const [web, backend] = await Promise.all([newGitRemote(), newGitRemote()])
  const webCommit = await web.commit('main', { 'src/app.ts': 'export {}\n' })
  const page = await signIn('qa_engineer', `/projects/${id}`)
  await page.getByRole('button', { name: 'Explorer' }).click()
  await page.getByRole('button', { name: 'Remote Repository' }).click()
  await expect(page.getByRole('dialog', { name: 'Remote Repository' })).toBeVisible()

  await registerRepository(page, 'Web', web.url)
  await registerRepository(page, 'Backend', backend.url)

  const item = repositoryItem(page, 'Web')
  await expect(item.getByRole('status')).toHaveText('Synced')
  await expect(item).toContainText(web.url)
  await expect(item).toContainText('main')
  await expect(item).toContainText(webCommit.slice(0, 8))
  await expect(repositoryItem(page, 'Backend').getByRole('status')).toHaveText('Synced')
})

test('syncs on request and shows the new commit', async ({ engineerApi, newGitRemote, signIn }) => {
  const { id } = await createPrivateProject(engineerApi)
  const remote = await newGitRemote()
  const { name } = await createSyncedRepository(engineerApi, id, remote.url)
  const page = await signIn('qa_engineer', `/projects/${id}/tracked-repositories`)
  const item = repositoryItem(page, name)
  await expect(item.getByRole('status')).toHaveText('Synced')

  const commit = await remote.commit('main', { 'README.md': '# Shop 2\n' })
  await item.getByRole('button', { name: `Sync ${name} now` }).click()

  await expect(item).toContainText(commit.slice(0, 8))
})

test('follows a long sync until it settles, then stops asking', async ({ engineerApi, signIn }) => {
  const host = await startStalledHost()
  const { id } = await createPrivateProject(engineerApi)
  await trackSlowRepository(engineerApi, id, host)
  const path = `/api/v1/projects/${id}/tracked-repositories`
  const page = await signIn('qa_engineer', `/projects/${id}/tracked-repositories`)
  const requestsInMinute = countRequests(page, path)
  const item = repositoryItem(page, 'Slow')
  await expect(item.getByRole('status')).toHaveText('Syncing')
  await expect(item.getByRole('button', { name: 'Sync Slow now' })).toBeDisabled()
  // Timers that start from here on follow the test's clock.
  await page.clock.install()

  // A lost answer on the way does not take the list away.
  await page.route(`**${path}`, (route) => route.abort(), { times: 1 })
  await page.waitForEvent('requestfailed', (request) => request.url().endsWith(path))
  await expect.poll(requestsInMinute).toBeGreaterThan(0)
  await expect(item.getByRole('status')).toHaveText('Syncing')

  await page.keyboard.press('Escape')
  await page.getByRole('link', { name: 'Projects' }).click()
  await expect(page.getByRole('button', { name: 'Create Project' })).toBeVisible()
  expect(await requestsInMinute()).toBe(0)

  await page.goBack()
  await page.getByRole('button', { name: 'Remote Repository' }).click()
  await expect(item.getByRole('status')).toHaveText('Syncing')
  host.hangUp()
  await expect(async () => {
    await requestsInMinute()
    await expect(item.getByRole('status')).toHaveText('Failed', { timeout: 200 })
  }).toPass()
  await expect(item).toContainText('The remote did not answer as a Git server')
  expect(await requestsInMinute()).toBe(0)
  await host.close()
})

test('stops asking once the Project is gone', async ({ adminApi, signIn }) => {
  const host = await startStalledHost()
  const { id } = await createProject(adminApi)
  await trackSlowRepository(adminApi, id, host)
  const page = await signIn('qa_engineer', `/projects/${id}/tracked-repositories`)
  const requestsInMinute = countRequests(page, `/api/v1/projects/${id}/tracked-repositories`)
  await expect(repositoryItem(page, 'Slow').getByRole('status')).toHaveText('Syncing')
  await page.clock.install()
  await expect.poll(requestsInMinute).toBeGreaterThan(0)

  expect((await adminApi.delete(`/api/v1/projects/${id}`)).status()).toBe(204)

  await expect(page.getByRole('main').getByText('This no longer exists')).toBeVisible()
  await expect(page.getByRole('dialog', { name: 'Remote Repository' })).toHaveCount(0)
  expect(await requestsInMinute()).toBe(0)
  await host.close()
})

test('says what to do about a repository that does not exist', async ({ engineerApi, signIn }) => {
  const { id } = await createPrivateProject(engineerApi)
  const page = await signIn('qa_engineer', `/projects/${id}/tracked-repositories`)

  await registerRepository(page, 'Typo', 'file:///no/such/repository.git')

  const item = repositoryItem(page, 'Typo')
  await expect(item.getByRole('status')).toHaveText('Failed')
  await expect(item).toContainText('There is no repository at this address')
  await expect(item).toContainText('Check the remote URL')
  await expect(item).not.toContainText('Last synced')
})

test('changes and deletes a repository', async ({ engineerApi, newGitRemote, signIn }) => {
  const { id } = await createPrivateProject(engineerApi)
  const [remote, movedRemote] = await Promise.all([newGitRemote(), newGitRemote()])
  const movedCommit = await movedRemote.commit('main', { 'MOVED.md': 'Moved here\n' })
  const { name } = await createSyncedRepository(engineerApi, id, remote.url)
  const page = await signIn('qa_engineer', `/projects/${id}/tracked-repositories`)

  await chooseAction(page, name, 'Edit')
  const form = page.getByRole('dialog', { name: `Edit ${name}` })
  await expect(form.getByLabel('Remote URL')).toHaveValue(remote.url)
  await form.getByLabel('Name').fill('Moved')
  await form.getByLabel('Remote URL').fill(movedRemote.url)
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(repositoryItem(page, 'Moved')).toContainText(movedCommit.slice(0, 8))

  await chooseAction(page, 'Moved', 'Delete')
  const confirmation = page.getByRole('dialog', { name: 'Delete Moved?' })
  await confirmation.getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByText('No remote repositories yet')).toBeVisible()
})

test('shows the trusted SSH host key and warns when the host presents another', async ({
  engineerApi,
  newGitRemote,
  signIn,
}) => {
  const { id } = await createPrivateProject(engineerApi)
  const remote = await newGitRemote()
  const repository = await createSyncedRepository(engineerApi, id, remote.url)
  // The server's own tests cover a real SSH host. Here only its answer matters.
  const sshHostKeyFingerprint = 'SHA256:uNiVztksCsDhcc0u9e8BrDXkOH9eXsAC8GkbDpoBEJU'
  const syncError = { code: 'SSH_HOST_KEY_CHANGED', message: 'The host key changed.' }
  const json = [{ ...repository, syncStatus: 'failed', syncError, sshHostKeyFingerprint }]
  const page = await signIn('qa_engineer')
  await page.route(`**/api/v1/projects/${id}/tracked-repositories`, (route) =>
    route.fulfill({ json }),
  )
  await page.goto(`/projects/${id}/tracked-repositories`)

  const item = repositoryItem(page, repository.name)
  await expect(item).toContainText('The SSH host presented another key than before')
  await expect(item).toContainText('delete this Tracked Repository and register it again')
  await expect(item).toContainText(sshHostKeyFingerprint)
  // What the last successful sync fetched stays usable.
  await expect(item).toContainText(repository.lastSyncedCommit.slice(0, 8))
})
