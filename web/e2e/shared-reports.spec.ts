import { expect, test } from './support/test'
import { createTestRunStage, testEnded, testsFound } from './support/test-runs'
import { changeDatabase } from './support/database'

test('publishes a reviewed run for signed-in and signed-out recipients', async ({
  adminApi,
  signIn,
  stack,
  browser,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const updated = await adminApi.patch(`/api/v1/projects/${stage.project.id}`, {
    data: {
      sharingSettings: {
        enabled: true,
        qaEngineersMayPublish: true,
        defaultExpiryDays: 7,
        maxExpiryDays: 90,
      },
    },
  })
  expect(updated.status()).toBe(200)
  const run = await stage.launch()
  await stage.waitUntilOver(run.id)
  const page = await signIn('admin', run.path)
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Share Test Run' })
  await dialog.getByLabel('Title', { exact: true }).fill('Release summary')
  await dialog.getByLabel('Summary', { exact: true }).fill('Reviewed for the client')
  await dialog.getByRole('button', { name: 'Access', exact: true }).click()
  await dialog.getByLabel('Internal name').fill('Private client name')
  await dialog.getByRole('button', { name: 'Preview', exact: true }).click()
  const preview = await dialog.locator('article').innerText()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
  const link = dialog.getByRole('link', { name: 'Open report' })
  await expect(link).toBeVisible()
  await dialog.getByRole('button', { name: 'Manage link' }).click()
  const expiry = dialog.getByText(/^Expires:/)
  const previousExpiry = await expiry.textContent()
  await dialog.getByLabel('New expiry').selectOption('30')
  await dialog.getByRole('button', { name: 'Change expiry' }).click()
  await expect(expiry).not.toHaveText(previousExpiry ?? '')
  const url = await link.getAttribute('href')
  if (!url) throw new Error('Published link has no URL')
  const recipient = await browser.newContext()
  const external = await recipient.newPage()
  await external.goto(url)
  await expect(external.getByText('Release summary')).toBeVisible()
  await expect(external.getByText('Reviewed for the client')).toBeVisible()
  expect(await external.locator('article').innerText()).toBe(preview)
  await expect(external.getByText('Private client name')).toHaveCount(0)
  await expect(external.getByRole('navigation')).toHaveCount(0)
  await dialog.getByRole('button', { name: 'Content', exact: true }).click()
  await dialog.getByLabel('Title', { exact: true }).fill('Developer summary')
  await dialog.getByRole('button', { name: 'Access', exact: true }).click()
  await dialog.getByLabel('Internal name').fill('Private developer name')
  await dialog.getByRole('button', { name: 'Preview', exact: true }).click()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
  const secondUrl = await dialog.getByRole('link', { name: 'Open report' }).getAttribute('href')
  if (!secondUrl) throw new Error('Second link has no URL')
  expect(secondUrl).not.toBe(url)
  const other = await recipient.newPage()
  await other.goto(secondUrl)
  await expect(other.getByText('Developer summary')).toBeVisible()
  await external.reload()
  await expect(external.getByText('Release summary')).toBeVisible()
  await page.goto(url)
  await expect(page.getByText('Release summary')).toBeVisible()
  await recipient.close()
})

test('publishes different reviewed result selections without exposing source failures', async ({
  adminApi,
  signIn,
  stack,
  browser,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  await adminApi.patch(`/api/v1/projects/${stage.project.id}`, {
    data: {
      sharingSettings: {
        enabled: true,
        qaEngineersMayPublish: true,
        defaultExpiryDays: 7,
        maxExpiryDays: 90,
      },
    },
  })
  await stage.script([
    testsFound(3),
    testEnded({ title: 'Passing test' }, 'passed'),
    testEnded({ title: 'Failing test', error: 'private stack detail' }, 'failed'),
    testEnded({ title: 'Flaky test' }, 'flaky'),
  ])
  const run = await stage.launch()
  await stage.waitUntilOver(run.id)
  // Set the persisted truncation flag to exercise a truncated run without
  // producing thousands of test events in this browser journey.
  await changeDatabase(
    stack.database,
    `UPDATE test_runs SET results_truncated = true WHERE id = '${run.id}'`,
  )
  await adminApi.put(`/api/v1/projects/${stage.project.id}/test-runs/${run.id}/publication-draft`, {
    data: { title: 'Attempted edit', counts: { total: 1, passed: 1, failed: 0 } },
  })
  const page = await signIn('admin', run.path)
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Share Test Run' })
  await dialog.getByLabel('Template').selectOption('client')
  await dialog.getByLabel('Filter results').selectOption('passed')
  await dialog.getByLabel('Passing test (passed)').check()
  await dialog.getByRole('button', { name: 'Preview', exact: true }).click()
  await expect(dialog).toContainText('This list is filtered')
  await expect(dialog).toContainText('Individual test details were truncated')
  const preview = await dialog.locator('article').innerText()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
  const clientURL = await dialog.getByRole('link', { name: 'Open report' }).getAttribute('href')
  if (!clientURL) throw new Error('Missing client URL')
  const recipient = await browser.newContext()
  const client = await recipient.newPage()
  await client.goto(clientURL)
  expect(await client.locator('article').innerText()).toBe(preview)
  await expect(client.getByText('Failing test')).toHaveCount(0)
  await expect(client.getByText('private stack detail')).toHaveCount(0)
  const token = clientURL.split('/').pop()
  const response = await adminApi.get(`/api/v1/shared-reports/${token}`)
  const body = await response.text()
  expect(body).not.toContain('Failing test')
  expect(body).not.toContain('private stack detail')
  expect(
    (JSON.parse(body) as { counts: { passed: number; failed: number; flaky: number } }).counts,
  ).toMatchObject({ passed: 1, failed: 1, flaky: 1 })
  await dialog.getByRole('button', { name: 'Content', exact: true }).click()
  await dialog.getByLabel('Template').selectOption('developer')
  await dialog.getByLabel('Filter results').selectOption('failed')
  await dialog.getByLabel('Failing test (failed)').check()
  await dialog.getByLabel('Reviewed failure description').last().fill('Reviewed failure')
  await dialog.getByRole('button', { name: 'Preview', exact: true }).click()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
  const developerURL = await dialog.getByRole('link', { name: 'Open report' }).getAttribute('href')
  if (!developerURL) throw new Error('Missing developer URL')
  const developer = await recipient.newPage()
  await developer.goto(developerURL)
  await developer.getByText('Failing test', { exact: false }).click()
  await expect(developer.getByText('Reviewed failure')).toBeVisible()
  await expect(developer.getByText('private stack detail')).toHaveCount(0)
  await client.reload()
  await expect(client.getByText('Failing test')).toHaveCount(0)
  await recipient.close()
})
