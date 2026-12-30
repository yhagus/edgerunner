import { expect, test } from './support/test'
import { createQaFinding } from './support/qa-findings'
import { createProject, createPrivateProject } from './support/projects'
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
  await adminApi.patch(`/api/v1/projects/${project.id}`, {
    data: { reportBranding: { organizationName: 'Finding brand', footer: 'Finding footer' } },
  })
  const finding = await createQaFinding(adminApi, project.id, {
    title: 'Private title',
    description: 'Original text',
    steps: ['First step', 'Second step'],
  })
  const draftPath = `/api/v1/projects/${project.id}/qa-findings/${finding.id}/publication-draft`
  const saved = await (await adminApi.put(draftPath, { data: { title: 'Draft title' } })).json()
  const staleReview = await adminApi.post(`${draftPath}/review`, {
    data: { revision: saved.revision, branding: { organizationName: 'Earlier brand' } },
  })
  expect(staleReview.status()).toBe(409)
  const page = await signIn('admin', finding.path)
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Share QA Finding' })
  await dialog.getByLabel('Title', { exact: true }).fill('Reviewed title')
  await dialog.getByLabel('Description', { exact: true }).fill('Reviewed text')
  await dialog.getByLabel('Expected behavior (optional)').fill('Expected result')
  await dialog.getByRole('button', { name: 'Preview', exact: true }).click()
  await expect(dialog.getByText('Finding brand')).toBeVisible()
  const preview = await dialog.locator('article').innerText()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
  await dialog.getByRole('button', { name: 'Manage link' }).click()
  const expiry = dialog.getByText(/^Expires:/)
  const previous = await expiry.textContent()
  await dialog.getByLabel('New expiry').selectOption('30')
  await dialog.getByRole('button', { name: 'Change expiry' }).click()
  await expect(expiry).not.toHaveText(previous ?? '')
  const url = await dialog.getByRole('link', { name: 'Open report' }).getAttribute('href')
  if (!url) throw new Error('Missing report URL')
  const recipient = await browser.newContext()
  const external = await recipient.newPage()
  await external.goto(url)
  await expect(external.getByText('Reviewed title')).toBeVisible()
  await expect(external.getByText('Finding brand')).toBeVisible()
  expect(await external.locator('article').innerText()).toBe(preview)
  const currentDraft = await (await adminApi.get(draftPath)).json()
  const secondResponse = await adminApi.post(`${draftPath}/publish`, {
    data: { revision: currentDraft.revision, expiryDays: 7 },
  })
  expect(secondResponse.ok()).toBe(true)
  const second = await secondResponse.json()
  const managePage = await signIn('admin', `/projects/${project.id}/shared-reports`)
  const secondCard = managePage
    .locator('article')
    .filter({ has: managePage.locator(`a[href="${second.url}"]`) })
  await expect(secondCard).toBeVisible()
  managePage.once('dialog', (confirmation) => confirmation.accept())
  await secondCard.getByRole('button', { name: 'Revoke link' }).click()
  await expect(secondCard).toHaveCount(0)
  await expect(managePage.getByText(/Status: revoked/)).toBeVisible()
  expect(
    (await adminApi.get(`/api/v1/shared-findings/${second.url.split('/').pop()}`)).status(),
  ).toBe(404)
  expect((await adminApi.get(`/api/v1/shared-findings/${url.split('/').pop()}`)).status()).toBe(200)
  await adminApi.patch(`/api/v1/projects/${project.id}`, {
    data: { reportBranding: { organizationName: 'New brand' } },
  })
  await external.reload()
  await expect(external.getByText('Finding brand')).toBeVisible()
  await expect(external.getByText('New brand')).toHaveCount(0)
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
  const management = await signIn('admin', `/projects/${project.id}/shared-reports`)
  await expect(management.getByRole('heading', { name: 'Reviewed title' }).first()).toBeVisible()
  await management.getByLabel('Search').fill('no such report')
  await expect(management.getByText('No Shared Reports found.')).toBeVisible()
  await management.getByLabel('Search').fill('Reviewed')
  await management.getByLabel('State').selectOption('active')
  await expect(management.getByRole('heading', { name: 'Reviewed title' })).toBeVisible()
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
  expect(stale.status()).toBe(200)
  const staleDraft = await stale.json()
  const staleReview = await adminApi.post(`${path}/review`, {
    data: { revision: staleDraft.revision },
  })
  expect((await staleReview.json()).reviewed).toBe(true)
  const rejected = await adminApi.post(`${path}/publish`, {
    data: { revision: staleDraft.revision, expiryDays: 7 },
  })
  expect(rejected.status()).toBe(409)
  expect((await rejected.json()).errorCode).toBe('PUBLICATION_DRAFT_CHANGED')
})

test('requires membership and prevents publishing agent drafts and inaccessible related runs', async ({
  adminApi,
  engineerApi,
  stack,
}) => {
  const privateProject = await createPrivateProject(adminApi)
  const privateFinding = await createQaFinding(adminApi, privateProject.id)
  const denied = await engineerApi.get(
    `/api/v1/projects/${privateProject.id}/qa-findings/${privateFinding.id}/publication-draft`,
  )
  expect(denied.status()).toBe(404)
  expect((await denied.json()).errorCode).toBe('NOT_FOUND')

  const stage = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const { project, run } = stage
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
  const finding = await createQaFinding(adminApi, project.id, { testRunId: run.id })
  const path = `/api/v1/projects/${project.id}/qa-findings/${finding.id}/publication-draft`
  const saved = await adminApi.put(path, { data: { title: 'Reviewed' } })
  expect(saved.status()).toBe(200)
  const draft = await saved.json()
  const review = await adminApi.post(`${path}/review`, { data: { revision: draft.revision } })
  expect((await review.json()).reviewed).toBe(true)
  await changeDatabase(
    stack.database,
    `UPDATE qa_findings SET status = 'draft', origin = 'agent' WHERE id = '${finding.id}'`,
  )
  const rejectedDraft = await adminApi.post(`${path}/publish`, {
    data: { revision: draft.revision, expiryDays: 7 },
  })
  expect(rejectedDraft.status()).toBe(403)
  expect((await rejectedDraft.json()).errorCode).toBe('AUTH_FORBIDDEN')
  await changeDatabase(
    stack.database,
    `UPDATE qa_findings SET status = 'open' WHERE id = '${finding.id}'`,
  )
  // Eligibility requires the system QA role. Restore its grant before this
  // worker reuses the same role and database for another spec.
  const role = "SELECT id FROM roles WHERE name = 'qa_engineer' AND is_system"
  const removed = await changeDatabase(
    stack.database,
    `DELETE FROM role_permissions WHERE permission = 'test_runs:read' AND role_id IN (${role})`,
  )
  expect(removed).toBe('DELETE 1')
  try {
    const own = await engineerApi.put(path, {
      data: { title: 'Reviewed by engineer', relatedRunId: run.id },
    })
    expect(own.status(), await own.text()).toBe(200)
    const ownDraft = await own.json()
    const ownReview = await engineerApi.post(`${path}/review`, {
      data: { revision: ownDraft.revision },
    })
    expect((await ownReview.json()).reviewed).toBe(true)
    const deniedRun = await engineerApi.post(`${path}/publish`, {
      data: { revision: ownDraft.revision, expiryDays: 7 },
    })
    expect(deniedRun.status()).toBe(403)
    expect((await deniedRun.json()).errorCode).toBe('AUTH_FORBIDDEN')
    const withoutRun = await engineerApi.put(path, { data: { title: 'Reviewed by engineer' } })
    expect(withoutRun.status()).toBe(200)
    const safe = await withoutRun.json()
    const safeReview = await engineerApi.post(`${path}/review`, {
      data: { revision: safe.revision },
    })
    expect((await safeReview.json()).reviewed).toBe(true)
    const allowed = await engineerApi.post(`${path}/publish`, {
      data: { revision: safe.revision, expiryDays: 7 },
    })
    expect(allowed.status(), await allowed.text()).toBe(200)
  } finally {
    const restored = await changeDatabase(
      stack.database,
      `INSERT INTO role_permissions (role_id, permission) VALUES ((${role}), 'test_runs:read')`,
    )
    expect(restored).toBe('INSERT 0 1')
  }
})

test('protects a published finding with its own password', async ({
  adminApi,
  signIn,
  browser,
}) => {
  const project = await createProject(adminApi)
  await adminApi.patch(`/api/v1/projects/${project.id}`, {
    data: {
      sharingSettings: {
        enabled: true,
        qaEngineersMayPublish: true,
        requirePasswords: true,
        defaultExpiryDays: 7,
        maxExpiryDays: 90,
      },
    },
  })
  const finding = await createQaFinding(adminApi, project.id, {
    title: 'Private finding',
    description: 'Description',
  })
  const page = await signIn('admin', finding.path)
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Share QA Finding' })
  await dialog.getByLabel('Title', { exact: true }).fill('Protected finding')
  await dialog.getByRole('button', { name: 'Access', exact: true }).click()
  await dialog.getByLabel('Password').fill('finding 密碼')
  await dialog.getByRole('button', { name: 'Preview', exact: true }).click()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
  const url = await dialog.getByRole('link', { name: 'Open report' }).getAttribute('href')
  if (!url) throw new Error('Missing protected finding URL')
  const context = await browser.newContext()
  const recipient = await context.newPage()
  await recipient.goto(url)
  await expect(recipient.getByRole('heading', { name: 'Password required' })).toBeVisible()
  await expect(recipient.getByText('Protected finding')).toHaveCount(0)
  await recipient.getByLabel('Password').fill('finding 密碼')
  await recipient.getByRole('button', { name: 'Open report' }).click()
  await expect(recipient.getByText('Protected finding')).toBeVisible()
  await context.close()
})

test('engineer searches and manages only their own Shared Reports', async ({
  adminApi,
  engineerApi,
  signIn,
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
  const finding = await createQaFinding(adminApi, project.id)
  const draftPath = `/api/v1/projects/${project.id}/qa-findings/${finding.id}/publication-draft`
  async function publish(api: typeof adminApi, title: string, internalName: string) {
    const saved = await api.put(draftPath, { data: { title, internalName } })
    expect(saved.status(), await saved.text()).toBe(200)
    const draft = await saved.json()
    const review = await api.post(`${draftPath}/review`, { data: { revision: draft.revision } })
    expect(review.status(), await review.text()).toBe(200)
    const result = await api.post(`${draftPath}/publish`, {
      data: { revision: draft.revision, expiryDays: 7 },
    })
    expect(result.status(), await result.text()).toBe(200)
    return result.json()
  }
  const ownerLink = await publish(adminApi, 'Owner report', 'Owner audience')
  const clientLink = await publish(engineerApi, 'Engineer client report', 'Client audience')
  const developerLink = await publish(
    engineerApi,
    'Engineer developer report',
    'Developer audience',
  )
  const page = await signIn('qa_engineer', `/projects/${project.id}/shared-reports`)
  await expect(page.getByRole('heading', { name: 'Owner report' })).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Engineer client report' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Engineer developer report' })).toBeVisible()
  await page.getByLabel('Search').fill('Client audience')
  const client = page.locator('article').filter({ hasText: 'Engineer client report' })
  await expect(client).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Engineer developer report' })).toHaveCount(0)
  await expect(client.getByRole('link', { name: 'Open report' })).toHaveAttribute(
    'href',
    clientLink.url,
  )
  const expires = await client.getByText(/Status: active/).textContent()
  await client.getByLabel('New expiry').selectOption('30')
  await client.getByRole('button', { name: 'Change expiry' }).click()
  await expect(client.getByText(/Status: active/)).not.toHaveText(expires ?? '')
  page.once('dialog', (confirmation) => confirmation.accept())
  await client.getByRole('button', { name: 'Revoke link' }).click()
  await expect(client).toContainText('Status: revoked')
  await page.getByLabel('State').selectOption('active')
  await expect(client).toHaveCount(0)
  await page.getByLabel('Search').fill('Developer audience')
  await expect(page.getByRole('heading', { name: 'Engineer developer report' })).toBeVisible()
  expect(
    (await adminApi.get(`/api/v1/shared-findings/${clientLink.url.split('/').pop()}`)).status(),
  ).toBe(404)
  expect(
    (await adminApi.get(`/api/v1/shared-findings/${developerLink.url.split('/').pop()}`)).status(),
  ).toBe(200)
  expect(
    (await adminApi.get(`/api/v1/shared-findings/${ownerLink.url.split('/').pop()}`)).status(),
  ).toBe(200)
})
