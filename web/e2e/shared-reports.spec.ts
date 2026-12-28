import { expect, test } from './support/test'
import { createTestRunStage } from './support/test-runs'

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
