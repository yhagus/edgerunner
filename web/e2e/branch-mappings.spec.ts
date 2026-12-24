import type { Page } from '@playwright/test'
import { createProject, createSyncedRepository } from './support/projects'
import { createTargetEnvironment, mapBranch } from './support/target-environments'
import { expect, test } from './support/test'

function mappingItem(page: Page, repositoryName: string) {
  return page.getByRole('list', { name: 'Branch Mappings' }).getByRole('listitem', {
    name: repositoryName,
  })
}

function branchPicker(page: Page, repositoryName: string) {
  return page.getByRole('button', { name: `Branch of ${repositoryName}` })
}

async function openBranchPicker(page: Page, repositoryName: string) {
  await branchPicker(page, repositoryName).click()
  return page.getByPlaceholder('Search branches')
}

test('maps a branch found by searching, then follows the default branch again', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const { id } = await createProject(adminApi)
  const remote = await newGitRemote()
  const stagingCommit = await remote.commit('staging', { 'src/price.ts': 'export {}\n' })
  const { name } = await createSyncedRepository(adminApi, id, remote.url)
  const stg = await createTargetEnvironment(adminApi, id)
  const page = await signIn('qa_engineer', `/projects/${id}/environments/${stg.id}`)
  const item = mappingItem(page, name)
  await expect(item).toContainText('Follows the default branch')
  await expect(item).toContainText('main')

  const search = await openBranchPicker(page, name)
  await expect(page.getByRole('option', { name: 'feature/login' })).toBeVisible()
  await search.fill('STAG')
  await expect(page.getByRole('option', { name: 'feature/login' })).toHaveCount(0)
  await page.getByRole('option', { name: 'staging', exact: true }).click()

  await expect(item).toContainText('Mapped to a branch')
  await expect(item).toContainText('staging')
  await expect(item).toContainText(stagingCommit.slice(0, 8))
  await page.reload()
  await expect(item).toContainText('Mapped to a branch')

  await openBranchPicker(page, name)
  await page.getByRole('option', { name: 'Follow the default branch' }).click()
  await expect(item).toContainText('Follows the default branch')
  await expect(item).toContainText('main')
})

test('keeps showing a mapped branch that is missing until another is chosen', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const { id } = await createProject(adminApi)
  const remote = await newGitRemote()
  const repository = await createSyncedRepository(adminApi, id, remote.url)
  const stg = await createTargetEnvironment(adminApi, id)
  await mapBranch(adminApi, stg, repository.id, 'release/9')
  const page = await signIn('qa_engineer', `/projects/${id}/environments/${stg.id}`)

  const item = mappingItem(page, repository.name)
  await expect(item).toContainText('Branch missing')
  await expect(branchPicker(page, repository.name)).toContainText('release/9')

  await openBranchPicker(page, repository.name)
  await page.getByRole('option', { name: 'staging', exact: true }).click()
  await expect(branchPicker(page, repository.name)).toContainText('staging')
  await expect(item).not.toContainText('Branch missing')
})

test('maps a branch by name before the repository is synced', async ({ adminApi, signIn }) => {
  const { id } = await createProject(adminApi)
  const data = { name: 'Backend', remoteUrl: 'file:///no/such/repository.git' }
  const created = await adminApi.post(`/api/v1/projects/${id}/tracked-repositories`, { data })
  expect(created.status(), await created.text()).toBe(201)
  const stg = await createTargetEnvironment(adminApi, id)
  const page = await signIn('qa_engineer', `/projects/${id}/environments/${stg.id}`)
  const item = mappingItem(page, 'Backend')
  await expect(item).toContainText('Not synced yet')

  const search = await openBranchPicker(page, 'Backend')
  await expect(page.getByText('This repository has no synced branches yet')).toBeVisible()
  await search.fill('not a branch')
  await page.getByRole('option', { name: 'Use “not a branch”' }).click()
  await expect(page.getByText('Must be a valid Git branch name', { exact: true })).toBeVisible()
  await openBranchPicker(page, 'Backend')
  await search.fill('develop')
  await page.getByRole('option', { name: 'Use “develop”' }).click()

  await expect(branchPicker(page, 'Backend')).toContainText('develop')
  await expect(item).toContainText('Mapped to a branch')
  await expect(item).toContainText('Not synced yet')
})
