import { generateKeyPairSync, randomUUID } from 'node:crypto'
import type { Page } from '@playwright/test'
import { createEmptyGitRemote } from './support/git-remote'
import { createProject, createSyncedRepository } from './support/projects'
import { startStalledHost } from './support/stalled-host'
import { expect, test } from './support/test'

function repositoryItem(page: Page, name: string) {
  return page.getByRole('listitem', { name })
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
