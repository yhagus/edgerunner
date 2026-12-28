import { roleAccounts } from './support/accounts'
import { createPrivateProject, createProject } from './support/projects'
import { createQaFinding } from './support/qa-findings'
import { expect, test } from './support/test'

test('owner sets Project sharing limits and reloads them', async ({ apiAs, signIn }) => {
  const { id } = await createPrivateProject(await apiAs(roleAccounts.qa_engineer))
  const page = await signIn('qa_engineer', `/projects/${id}/sharing-settings`)
  const enabled = page.getByLabel('Enable public sharing')
  await expect(enabled).not.toBeChecked()
  await enabled.check()
  await page.getByLabel('Require passwords').check()
  await page.getByRole('button', { name: 'Save settings' }).click()
  await page.reload()
  await expect(enabled).toBeChecked()
  await expect(page.getByLabel('Require passwords')).toBeChecked()
})

test('members see why a finding can or cannot be shared', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  const finding = await createQaFinding(adminApi, project.id)
  const settings = { ...project.sharingSettings, enabled: true }
  const response = await adminApi.patch(`/api/v1/projects/${project.id}`, {
    data: { sharingSettings: settings },
  })
  expect(response.ok()).toBe(true)
  const page = await signIn('qa_engineer', finding.path)
  await expect(page.getByLabel('Sharing eligibility')).toContainText('Eligible to share')
  const viewerPage = await signIn('viewer', finding.path)
  await expect(viewerPage.getByLabel('Sharing eligibility')).toContainText(
    'Your role or the Project policy',
  )
})
