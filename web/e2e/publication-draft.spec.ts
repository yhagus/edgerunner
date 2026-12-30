import { expect, test } from './support/test'
import { createTestRunStage, testEnded, testsFound } from './support/test-runs'

test('saves, resumes and previews a private publication draft', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const settings = {
    enabled: true,
    qaEngineersMayPublish: true,
    defaultExpiryDays: 7,
    maxExpiryDays: 90,
  }
  const updated = await adminApi.patch(`/api/v1/projects/${stage.project.id}`, {
    data: { sharingSettings: settings },
  })
  expect(updated.status()).toBe(200)
  await stage.script([testsFound(1), testEnded({ title: 'A test' }, 'passed')])
  const run = await stage.launch()
  await stage.waitUntilOver(run.id)
  const page = await signIn('admin', run.path)
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Share Test Run' })
  await dialog.getByLabel('Title', { exact: true }).fill('Release report')
  await dialog.getByLabel('Summary', { exact: true }).fill('First summary')
  await expect
    .poll(async () => {
      const response = await adminApi.get(
        `/api/v1/projects/${stage.project.id}/test-runs/${run.id}/publication-draft`,
      )
      return (await response.json()).summary
    })
    .toBe('First summary')
  await page.keyboard.press('Escape')
  await page.reload()
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  await expect(dialog.getByLabel('Title', { exact: true })).toHaveValue('Release report')
  await dialog
    .getByLabel('Summary', { exact: true })
    .fill('<script>private text</script> person@example.com')
  await dialog.getByRole('button', { name: 'Preview' }).click()
  await expect(dialog).toContainText('<script>private text</script>')
  await expect(dialog).toContainText('Recorded outcome: passed')
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await expect(dialog).toContainText('Summary: Review possible personal information.')
  await dialog.getByLabel('I reviewed the possible personal information in this version.').check()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await expect(dialog).toContainText('This version has been reviewed.')
  await dialog.getByRole('button', { name: 'Content' }).click()
  await dialog.getByLabel('Summary', { exact: true }).fill('token: synthetic-secret')
  await dialog.getByRole('button', { name: 'Preview' }).click()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await expect(dialog).toContainText('Summary: Remove sensitive text before review.')
  await dialog.getByRole('button', { name: 'Content' }).click()
  await dialog.getByLabel('Summary', { exact: true }).fill('Changed after review')
  await dialog.getByRole('button', { name: 'Preview' }).click()
  await expect(dialog).toContainText('Review this version before publication.')
  await expect(dialog).toContainText('Changed after review')
})

test('checks branding text and invalidates review after branding changes', async ({
  adminApi,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const projectPath = `/api/v1/projects/${stage.project.id}`
  await adminApi.patch(projectPath, {
    data: {
      sharingSettings: {
        enabled: true,
        qaEngineersMayPublish: true,
        defaultExpiryDays: 7,
        maxExpiryDays: 90,
      },
    },
  })
  await adminApi.patch(projectPath, {
    data: { reportBranding: { footer: 'token: synthetic-secret' } },
  })
  const run = await stage.launch()
  await stage.waitUntilOver(run.id)
  const path = `${projectPath}/test-runs/${run.id}/publication-draft`
  const draft = await (await adminApi.put(path, { data: { title: 'Release report' } })).json()
  const blocked = await (
    await adminApi.post(`${path}/review`, {
      data: { revision: draft.revision, branding: { footer: 'token: synthetic-secret' } },
    })
  ).json()
  expect(blocked.reviewed).toBe(false)
  expect(blocked.textIssues).toContainEqual({ section: 'branding.footer', blocked: true })
  await adminApi.patch(projectPath, { data: { reportBranding: { footer: 'Public footer' } } })
  const stale = await adminApi.post(`${path}/review`, { data: { revision: draft.revision } })
  expect(stale.status()).toBe(409)
  const updated = await (await adminApi.get(path)).json()
  const stalePreview = await adminApi.post(`${path}/review`, {
    data: { revision: updated.revision, branding: { footer: 'token: synthetic-secret' } },
  })
  expect(stalePreview.status()).toBe(409)
  const reviewed = await (
    await adminApi.post(`${path}/review`, {
      data: { revision: updated.revision, branding: { footer: 'Public footer' } },
    })
  ).json()
  expect(reviewed.reviewed).toBe(true)
  await adminApi.patch(projectPath, {
    data: { reportBranding: { footer: 'Changed after review' } },
  })
  const changed = await (await adminApi.get(path)).json()
  expect(changed.reviewed).toBe(false)
  expect(changed.revision).not.toBe(updated.revision)
})
