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
  await page.getByLabel('Logo', { exact: true }).setInputFiles({
    name: 'logo.png',
    mimeType: 'image/png',
    buffer: Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGP4z8DwHwAFAAH/iZk9HQAAAABJRU5ErkJggg==',
      'base64',
    ),
  })
  await expect(page.getByRole('img', { name: 'Selected report logo' })).toBeVisible()
  await page.getByLabel('Organization name').fill('Example organization')
  await page.getByLabel('Accent color').fill('#123456')
  await page.getByLabel('Report footer').fill('A footer')
  await page.getByLabel('Confidentiality notice').fill('Confidential')
  await page.getByRole('button', { name: 'Save settings' }).click()
  await expect(page.getByText('Sharing settings saved', { exact: true })).toBeVisible()
  await page.reload()
  await expect(enabled).toBeChecked()
  await expect(page.getByLabel('Require passwords')).toBeChecked()
  await expect(page.getByRole('img', { name: 'Selected report logo' })).toBeVisible()
  await expect(page.getByLabel('Organization name')).toHaveValue('Example organization')
  await expect(page.getByLabel('Accent color')).toHaveValue('#123456')
  await expect(page.getByLabel('Report footer')).toHaveValue('A footer')
  await expect(page.getByLabel('Confidentiality notice')).toHaveValue('Confidential')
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

test('disabling sharing requires confirmation and cancelling preserves it', async ({
  apiAs,
  signIn,
}) => {
  const api = await apiAs(roleAccounts.qa_engineer)
  const project = await createPrivateProject(api)
  const enabled = await api.patch(`/api/v1/projects/${project.id}`, {
    data: { sharingSettings: { ...project.sharingSettings, enabled: true } },
  })
  expect(enabled.ok()).toBe(true)
  const page = await signIn('qa_engineer', `/projects/${project.id}/sharing-settings`)
  await page.getByLabel('Enable public sharing').uncheck()
  page.once('dialog', async (dialog) => {
    expect(dialog.message()).toContain('revoke')
    await dialog.dismiss()
  })
  await page.getByRole('button', { name: 'Save settings' }).click()
  await page.reload()
  await expect(page.getByLabel('Enable public sharing')).toBeChecked()
  await page.getByLabel('Enable public sharing').uncheck()
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: 'Save settings' }).click()
  await expect(page.getByText('Sharing settings saved', { exact: true })).toBeVisible()
  await page.reload()
  await expect(page.getByLabel('Enable public sharing')).not.toBeChecked()
})
