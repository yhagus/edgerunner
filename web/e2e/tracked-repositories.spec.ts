import { generateKeyPairSync, randomUUID } from 'node:crypto'
import type { APIRequestContext, Page } from '@playwright/test'
import { createEmptyGitRemote } from './support/git-remote'
import { createProject, createSyncedRepository } from './support/projects'
import { startStalledHost } from './support/stalled-host'
import { expect, test } from './support/test'

function repositoryItem(page: Page, name: string) {
  return page.getByRole('listitem', { name })
}

/** Stores a Git Credential for SSH remotes and returns its ID. */
async function createSshKey(adminApi: APIRequestContext): Promise<string> {
  const { privateKey } = generateKeyPairSync('ed25519')
  const secret = privateKey.export({ type: 'pkcs8', format: 'pem' })
  const data = { name: `Key ${randomUUID()}`, kind: 'ssh_key', secret }
  const created = await adminApi.post('/api/v1/git-credentials', { data })
  expect(created.status(), await created.text()).toBe(201)
  return (await created.json()).id
}

async function chooseAction(page: Page, name: string, action: string) {
  await page.getByRole('button', { name: `Actions for ${name}` }).click()
  await page.getByRole('menuitem', { name: action }).click()
}

async function registerRepository(page: Page, name: string, remoteUrl: string) {
  await page.getByRole('button', { name: 'Register repository' }).first().click()
  const form = page.getByRole('dialog', { name: 'Register Tracked Repository' })
  await form.getByLabel('Name').fill(name)
  await form.getByLabel('Remote URL').fill(remoteUrl)
  await form.getByRole('button', { name: 'Register' }).click()
  await expect(form).toBeHidden()
}

test('registers two repositories and follows their first sync', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const { id } = await createProject(adminApi)
  const [web, backend] = await Promise.all([newGitRemote(), newGitRemote()])
  const webCommit = await web.commit('main', { 'src/app.ts': 'export {}\n' })
  const page = await signIn('qa_engineer', `/projects/${id}`)
  await expect(page).toHaveURL(`/projects/${id}/tracked-repositories`)

  await registerRepository(page, 'Web', web.url)
  await registerRepository(page, 'Backend', backend.url)

  const item = repositoryItem(page, 'Web')
  await expect(item.getByRole('status')).toHaveText('Synced')
  await expect(item).toContainText(web.url)
  await expect(item).toContainText('main')
  await expect(item).toContainText(webCommit.slice(0, 8))
  await expect(repositoryItem(page, 'Backend').getByRole('status')).toHaveText('Synced')
})

test('syncs on request and shows the new commit', async ({ adminApi, newGitRemote, signIn }) => {
  const { id } = await createProject(adminApi)
  const remote = await newGitRemote()
  const { name } = await createSyncedRepository(adminApi, id, remote.url)
  const page = await signIn('qa_engineer', `/projects/${id}/tracked-repositories`)
  const item = repositoryItem(page, name)
  await expect(item.getByRole('status')).toHaveText('Synced')

  const commit = await remote.commit('main', { 'README.md': '# Shop 2\n' })
  await item.getByRole('button', { name: `Sync ${name} now` }).click()

  await expect(item).toContainText(commit.slice(0, 8))
})

test('follows a long sync until it settles, then stops asking', async ({ adminApi, signIn }) => {
  const host = await startStalledHost()
  const { id } = await createProject(adminApi)
  const gitCredentialId = await createSshKey(adminApi)
  const path = `/api/v1/projects/${id}/tracked-repositories`
  const data = { name: 'Slow', remoteUrl: `ssh://git@${host.address}/shop.git`, gitCredentialId }
  expect((await adminApi.post(path, { data })).status()).toBe(201)

  const page = await signIn('qa_engineer', `/projects/${id}/tracked-repositories`)
  let requestCount = 0
  page.on('request', (request) => {
    if (request.url().endsWith(path)) requestCount++
  })
  /** Lets a minute pass on the page and tells how often it asked for the list. */
  const requestsInMinute = async () => {
    const countBefore = requestCount
    await page.clock.runFor('01:00')
    return requestCount - countBefore
  }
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

  await page.getByRole('link', { name: 'Projects' }).click()
  await expect(page.getByRole('button', { name: 'Create Project' })).toBeVisible()
  expect(await requestsInMinute()).toBe(0)

  await page.goBack()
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

test('says what to do about a repository that does not exist', async ({ adminApi, signIn }) => {
  const { id } = await createProject(adminApi)
  const page = await signIn('qa_engineer', `/projects/${id}/tracked-repositories`)

  await registerRepository(page, 'Typo', 'file:///no/such/repository.git')

  const item = repositoryItem(page, 'Typo')
  await expect(item.getByRole('status')).toHaveText('Failed')
  await expect(item).toContainText('There is no repository at this address')
  await expect(item).toContainText('Check the remote URL')
  await expect(item).not.toContainText('Last synced')
})
