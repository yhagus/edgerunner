import { expect, test } from './support/test'
import { createQaFinding } from './support/qa-findings'
import { createProject } from './support/projects'
import { createSampleTestRun } from './support/test-runs'
import { changeDatabase } from './support/database'

test('publishes a reviewed finding without exposing its source or later edits', async ({
  adminApi,
  signIn,
  browser,
}) => {
  const project = await createProject(adminApi)
  const settings = await adminApi.patch(`/api/v1/projects/${project.id}`, {
    data: {
      sharingSettings: {
        enabled: true,
        qaEngineersMayPublish: true,
        defaultExpiryDays: 7,
        maxExpiryDays: 90,
      },
    },
  })
  expect(settings.status()).toBe(200)
  const finding = await createQaFinding(adminApi, project.id, {
    title: 'Private title',
    description: 'Original text',
    steps: ['First step', 'Second step'],
  })
  const page = await signIn('admin', finding.path)
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Share QA Finding' })
  await dialog.getByLabel('Title', { exact: true }).fill('Reviewed title')
  await dialog.getByLabel('Description', { exact: true }).fill('Reviewed text')
  await dialog.getByLabel('Expected behavior (optional)').fill('Expected result')
  await dialog.getByRole('button', { name: 'Preview', exact: true }).click()
  const preview = await dialog.locator('article').innerText()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
  const url = await dialog.getByRole('link', { name: 'Open report' }).getAttribute('href')
  if (!url) throw new Error('Missing report URL')
  const recipient = await browser.newContext()
  const external = await recipient.newPage()
  await external.goto(url)
  await expect(external.getByText('Reviewed title')).toBeVisible()
  expect(await external.locator('article').innerText()).toBe(preview)
  await expect(external.getByText('Actual behavior')).toHaveCount(0)
  const response = await adminApi.get(`/api/v1/shared-findings/${url.split('/').pop()}`)
  const body = await response.text()
  expect(body).not.toContain('Original text')
  expect(body).not.toContain('createdBy')
  const edit = await adminApi.patch(`/api/v1/projects/${project.id}/qa-findings/${finding.id}`, {
    data: { title: 'Changed source' },
  })
  expect(edit.ok()).toBeTruthy()
  await external.reload()
  await expect(external.getByText('Reviewed title')).toBeVisible()
  const disable = await adminApi.patch(`/api/v1/projects/${project.id}`, {
    data: {
      sharingSettings: {
        enabled: false,
        qaEngineersMayPublish: true,
        defaultExpiryDays: 7,
        maxExpiryDays: 90,
      },
    },
  })
  expect(disable.ok()).toBeTruthy()
  const enable = await adminApi.patch(`/api/v1/projects/${project.id}`, {
    data: {
      sharingSettings: {
        enabled: true,
        qaEngineersMayPublish: true,
        defaultExpiryDays: 7,
        maxExpiryDays: 90,
      },
    },
  })
  expect(enable.ok()).toBeTruthy()
  await external.reload()
  await expect(external.getByText('This report is unavailable')).toBeVisible()
  await recipient.close()
})

test('only publishes a permitted, available related run summary', async ({
  adminApi,
  stack,
  signIn,
}) => {
  const stage = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const { project, run } = stage
  await adminApi.patch(`/api/v1/projects/${project.id}`, {
    data: {
      sharingSettings: {
        enabled: true,
        qaEngineersMayPublish: true,
        defaultExpiryDays: 7,
        maxExpiryDays: 90,
      },
    },
  })
  const artifacts = await stage.artifacts(run.id)
  const artifact = artifacts[0]
  if (!artifact) throw new Error('Missing sample artifact')
  const finding = await createQaFinding(adminApi, project.id, {
    testRunId: run.id,
    artifactIds: [artifact.id],
  })
  await changeDatabase(stack.database, `DELETE FROM artifacts WHERE id = '${artifact.id}'`)
  const page = await signIn('admin', finding.path)
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Share QA Finding' })
  await dialog.getByRole('button', { name: 'Evidence', exact: true }).click()
  await expect(
    dialog.getByText('Some Test Artifacts have expired and are unavailable.'),
  ).toBeVisible()
  const path = `/api/v1/projects/${project.id}/qa-findings/${finding.id}/publication-draft`
  const saved = await adminApi.put(path, {
    data: { title: 'Reviewed', description: 'Details', relatedRunId: run.id },
  })
  expect(saved.status()).toBe(200)
  const draft = await saved.json()
  const review = await adminApi.post(`${path}/review`, { data: { revision: draft.revision } })
  expect((await review.json()).reviewed).toBe(true)
  const published = await adminApi.post(`${path}/publish`, {
    data: { revision: draft.revision, expiryDays: 7 },
  })
  expect(published.status(), await published.text()).toBe(200)
  const { url } = await published.json()
  const response = await adminApi.get(`/api/v1/shared-findings/${url.split('/').pop()}`)
  expect((await response.json()).relatedRun.status).toBeTruthy()
  const stale = await adminApi.put(path, {
    data: { title: 'Reviewed', relatedRunId: '00000000-0000-0000-0000-000000000000' },
  })
  const staleDraft = await stale.json()
  await adminApi.post(`${path}/review`, { data: { revision: staleDraft.revision } })
  const rejected = await adminApi.post(`${path}/publish`, {
    data: { revision: staleDraft.revision, expiryDays: 7 },
  })
  expect(rejected.ok()).toBe(false)
})
