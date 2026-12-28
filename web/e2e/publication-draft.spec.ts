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
  await dialog.getByLabel('Summary').fill('First summary')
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
  await dialog.getByLabel('Summary').fill('<script>private text</script> person@example.com')
  await dialog.getByRole('button', { name: 'Preview' }).click()
  await expect(dialog).toContainText('<script>private text</script>')
  await expect(dialog).toContainText('Recorded outcome: passed')
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await expect(dialog).toContainText('summary: Review possible personal information.')
  await dialog.getByLabel('I reviewed the possible personal information in this version.').check()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await expect(dialog).toContainText('This version has been reviewed.')
  await dialog.getByRole('button', { name: 'Content' }).click()
  await dialog.getByLabel('Summary').fill('token: synthetic-secret')
  await dialog.getByRole('button', { name: 'Preview' }).click()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await expect(dialog).toContainText('summary: Remove sensitive text before review.')
  await dialog.getByRole('button', { name: 'Content' }).click()
  await dialog.getByLabel('Summary').fill('Changed after review')
  await dialog.getByRole('button', { name: 'Preview' }).click()
  await expect(dialog).toContainText('Review this version before publication.')
  await expect(dialog).toContainText('Changed after review')
})
