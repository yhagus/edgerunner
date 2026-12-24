import { createProject, createSyncedRepository } from './support/projects'
import { expect, test } from './support/test'

test.use({ serverSettings: { GIT_SYNC_INTERVAL: '1s' } })

test('syncs again and again without being asked', async ({ adminApi, newGitRemote, signIn }) => {
  const { id } = await createProject(adminApi)
  const remote = await newGitRemote()
  const repository = await createSyncedRepository(adminApi, id, remote.url)
  const page = await signIn('viewer', `/projects/${id}/tracked-repositories`)
  const item = page.getByRole('listitem', { name: repository.name })
  await expect(item).toContainText(repository.lastSyncedCommit.slice(0, 8))

  const commit = await remote.commit('main', { 'README.md': '# Shop 2\n' })

  await expect(async () => {
    await page.reload()
    await expect(item).toContainText(commit.slice(0, 8), { timeout: 1_000 })
  }).toPass({ timeout: 15_000 })
  await expect(item).toContainText('Synced')
})
