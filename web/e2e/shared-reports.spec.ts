import { expect, test } from './support/test'
import { createSampleTestRun, createTestRunStage, testEnded, testsFound } from './support/test-runs'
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
  await adminApi.patch(`/api/v1/projects/${stage.project.id}`, {
    data: {
      reportBranding: {
        organizationName: 'Example QA',
        accentColor: '#123456',
        footer: 'Reviewed footer',
        confidentialityNotice: 'Confidential',
        logoDataUrl:
          'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGP4z8DwHwAFAAH/iZk9HQAAAABJRU5ErkJggg==',
      },
    },
  })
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
  await expect(dialog.getByText('Example QA')).toBeVisible()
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
  await expect(external.getByText('Example QA')).toBeVisible()
  await expect(external.getByText('Reviewed footer')).toBeVisible()
  const publishedLogo = external.getByRole('img', { name: 'Organization logo' })
  await expect(publishedLogo).toBeVisible()
  const logoSource = await publishedLogo.getAttribute('src')
  if (!logoSource) throw new Error('Missing logo source')
  expect(logoSource).toMatch(/^data:image\/png;base64,/)

  await adminApi.patch(`/api/v1/projects/${stage.project.id}`, {
    data: { reportBranding: { organizationName: 'Later brand' } },
  })
  await external.reload()
  await expect(external.getByText('Example QA')).toBeVisible()
  await expect(publishedLogo).toHaveAttribute('src', logoSource)
  await expect(external.getByText('Later brand')).toHaveCount(0)
  expect(await external.locator('article').innerText()).toBe(preview)
  await expect(external.getByText('Private client name')).toHaveCount(0)
  await expect(external.getByRole('navigation')).toHaveCount(0)
  await external.setViewportSize({ width: 375, height: 812 })
  expect(await external.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
    375,
  )
  await external.setViewportSize({ width: 1280, height: 800 })
  await external.emulateMedia({ colorScheme: 'dark' })
  await expect(external.locator('main')).toHaveCSS('background-color', 'rgb(17, 24, 39)')
  await external.getByRole('button', { name: 'Light theme' }).click()
  await expect(external.locator('main')).toHaveCSS('background-color', 'rgb(255, 255, 255)')
  await external.getByRole('button', { name: 'Dark theme' }).click()
  await external.emulateMedia({ media: 'print' })
  await expect(external.locator('main')).toHaveCSS('background-color', 'rgb(255, 255, 255)')
  await expect(external.getByRole('button', { name: 'Light theme' })).toBeHidden()
  await external.emulateMedia({ media: 'screen' })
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
  await page.goto(`/projects/${stage.project.id}/shared-reports`)
  const clientLink = page.locator('article').filter({ hasText: 'Private client name' })
  await clientLink.getByText('Management history').click()
  await expect(clientLink.getByText(/· publish\s*$/)).toBeVisible()
  await clientLink.getByRole('button', { name: 'Update report' }).click()
  const update = page.getByRole('dialog', { name: 'Share Test Run' })
  await expect(update.getByLabel('Title', { exact: true })).toHaveValue('Release summary')
  await update.getByLabel('Title', { exact: true }).fill('Updated client summary')
  await external.reload()
  await expect(external.getByText('Release summary')).toBeVisible()
  await update.getByRole('button', { name: 'Preview', exact: true }).click()
  await update.getByRole('button', { name: 'Confirm review' }).click()
  // The recipient uses a separate context and can reload before the write commits.
  const republished = page.waitForResponse(
    `**/api/v1/projects/${stage.project.id}/test-runs/${run.id}/publication-draft/publish`,
  )
  await update.getByRole('button', { name: 'Republish', exact: true }).click()
  expect((await republished).status()).toBe(200)
  await external.reload()
  await expect(external.getByText('Updated client summary')).toBeVisible()
  await other.reload()
  await expect(other.getByText('Developer summary')).toBeVisible()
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
  await dialog.getByLabel('Failing test (failed)').uncheck()
  await dialog.getByLabel('Flaky test (flaky)').uncheck()
  await dialog.getByLabel('Filter results').selectOption('passed')
  await expect(dialog.getByLabel('Passing test (passed)')).toBeChecked()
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
  await dialog
    .getByLabel('QA notes', { exact: true })
    .fill('Private notes omitted from this audience')
  await dialog.getByLabel('Hide QA notes').check()
  await dialog.getByLabel('Hide duration').check()
  await dialog.getByLabel('Hide summary').check()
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
  const developerResponse = await adminApi.get(
    `/api/v1/shared-reports/${developerURL.split('/').pop()}`,
  )
  const developerBody = await developerResponse.text()
  expect(developerBody).not.toContain('Private notes omitted from this audience')
  expect(JSON.parse(developerBody)).toMatchObject({
    durationMs: 0,
    startedAt: null,
    finishedAt: null,
  })
  await expect(developer.getByText('Duration:', { exact: false })).toHaveCount(0)
  await client.reload()
  await expect(client.getByText('Failing test')).toHaveCount(0)
  await recipient.close()
})

test('keeps full counts for an 80-pass filtered selection', async ({
  adminApi,
  signIn,
  stack,
  browser,
}) => {
  test.setTimeout(120_000)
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
  const passing = Array.from({ length: 80 }, (_, i) => ({ title: `Passed ${i}` }))
  const failing = Array.from({ length: 20 }, (_, i) => ({ title: `Failed ${i}` }))
  await stage.script([
    testsFound(100),
    ...passing.map((item) => testEnded(item, 'passed')),
    ...failing.map((item) => testEnded(item, 'failed')),
  ])
  const run = await stage.launch()
  await stage.waitUntilOver(run.id)
  const path = `/api/v1/projects/${stage.project.id}/test-runs/${run.id}/publication-draft`
  const saved = await adminApi.put(path, {
    data: {
      title: 'Filtered report',
      template: 'client',
      showResults: true,
      results: passing.map(({ title }) => ({ id: `id of ${title}`, title })),
    },
  })
  expect(saved.status()).toBe(200)
  const page = await signIn('admin', run.path)
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Share Test Run' })
  await dialog.getByRole('button', { name: 'Preview', exact: true }).click()
  await expect(dialog).toContainText('Pass Rate: 80.00%')
  await expect(dialog).toContainText('This list is filtered')
  const preview = await dialog.locator('article').innerText()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
  const url = await dialog.getByRole('link', { name: 'Open report' }).getAttribute('href')
  if (!url) throw new Error('Missing URL')
  const context = await browser.newContext()
  const recipient = await context.newPage()
  await recipient.goto(url)
  expect(await recipient.locator('article').innerText()).toBe(preview)
  await expect(recipient.getByText('Pass Rate: 80.00%')).toBeVisible()
  const response = await adminApi.get(`/api/v1/shared-reports/${url.split('/').pop()}`)
  const body = await response.text()
  expect(body).not.toContain('Failed 0')
  expect((JSON.parse(body) as { counts: { passed: number; failed: number } }).counts).toMatchObject(
    { passed: 80, failed: 20 },
  )
  await context.close()
})

test('discloses genuinely truncated results in the recipient report', async ({
  adminApi,
  signIn,
  stack,
  browser,
}) => {
  test.setTimeout(180_000)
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
    testsFound(5001),
    ...Array.from({ length: 5001 }, (_, i) => testEnded({ title: `Test ${i}` }, 'passed')),
  ])
  const run = await stage.launch()
  // The counts arrive before the worker has finished storing all the results.
  // Wait for this large fixture to finish before opening the publication form.
  const path = `/api/v1/projects/${stage.project.id}/test-runs/${run.id}`
  await expect
    .poll(async () => (await adminApi.get(path)).json(), { timeout: 30_000 })
    .toMatchObject({ status: 'passed', counts: { passed: 5001 }, resultsTruncated: true })
  const page = await signIn('admin', run.path)
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Share Test Run' })
  await dialog.getByLabel('Title', { exact: true }).fill('Truncated run')
  await dialog.getByRole('button', { name: 'Preview', exact: true }).click()
  await expect(dialog).toContainText('Individual test details were truncated')
  await expect(dialog).toContainText('5001 passed')
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
  const url = await dialog.getByRole('link', { name: 'Open report' }).getAttribute('href')
  if (!url) throw new Error('Missing URL')
  const context = await browser.newContext()
  const recipient = await context.newPage()
  await recipient.goto(url)
  await expect(
    recipient.getByText('Individual test details were truncated', { exact: false }),
  ).toBeVisible()
  await expect(recipient.getByText('5001 passed', { exact: false })).toBeVisible()
  await context.close()
})

test('prompts a signed-out recipient before showing a protected report', async ({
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
        requirePasswords: true,
        defaultExpiryDays: 7,
        maxExpiryDays: 90,
      },
    },
  })
  const run = await stage.launch()
  await stage.waitUntilOver(run.id)
  const page = await signIn('admin', run.path)
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Share Test Run' })
  await dialog.getByLabel('Title', { exact: true }).fill('Protected title')
  await dialog.getByRole('button', { name: 'Access', exact: true }).click()
  await dialog.getByLabel('Password').fill('recipient password')
  await dialog.getByRole('button', { name: 'Preview', exact: true }).click()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
  const url = await dialog.getByRole('link', { name: 'Open report' }).getAttribute('href')
  if (!url) throw new Error('Missing protected report URL')
  const context = await browser.newContext()
  const recipient = await context.newPage()
  await recipient.goto(url)
  await expect(recipient.getByRole('heading', { name: 'Password required' })).toBeVisible()
  await expect(recipient.getByText('Protected title')).toHaveCount(0)
  await recipient.getByLabel('Password').fill('wrong')
  await recipient.getByRole('button', { name: 'Open report' }).click()
  await expect(recipient.getByRole('alert')).toBeVisible()
  await recipient.getByLabel('Password').fill('recipient password')
  await recipient.getByRole('button', { name: 'Open report' }).click()
  await expect(recipient.getByText('Protected title')).toBeVisible()
  await page.goto(url)
  await expect(page.getByRole('heading', { name: 'Password required' })).toBeVisible()
  await page.getByLabel('Password').fill('recipient password')
  await page.getByRole('button', { name: 'Open report' }).click()
  await expect(page.getByText('Protected title')).toBeVisible()
  await context.close()
})

test('reviews redacted screenshot pixels before sharing', async ({
  adminApi,
  stack,
  signIn,
  browser,
}) => {
  const stage = await createSampleTestRun(adminApi, stack.runnerDirectory)
  await adminApi.patch(`/api/v1/projects/${stage.project.id}`, {
    data: {
      sharingSettings: {
        enabled: true,
        qaEngineersMayPublish: true,
        allowEvidence: true,
        allowDownloads: true,
        defaultExpiryDays: 7,
        maxExpiryDays: 90,
      },
    },
  })
  const page = await signIn('admin', stage.run.path)
  await page.getByRole('button', { name: 'Share', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Share Test Run' })
  await dialog.getByLabel('Title', { exact: true }).fill('Reviewed screenshot')
  await dialog.getByRole('button', { name: 'Evidence', exact: true }).click()
  await dialog.getByRole('checkbox').first().check()
  const img = dialog.getByAltText('Screenshot for redaction')
  await expect(img).toBeVisible()
  const confirm = dialog.getByLabel(/I reviewed all selected/)
  await confirm.check()
  await img.scrollIntoViewIfNeeded()
  const box = await img.boundingBox()
  if (!box) throw new Error('Missing image')
  await page.mouse.move(box.x + 1, box.y + 1)
  await page.mouse.down()
  await page.mouse.move(box.x + 35, box.y + 35)
  await page.mouse.up()
  await expect(confirm).not.toBeChecked()
  await confirm.check()
  await dialog.getByRole('button', { name: 'Access', exact: true }).click()
  await dialog.getByLabel('Allow PDF download').check()
  await dialog.getByRole('button', { name: 'Preview', exact: true }).click()
  await dialog.getByRole('button', { name: 'Confirm review' }).click()
  await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
  const url = await dialog.getByRole('link', { name: 'Open report' }).getAttribute('href')
  const recipient = await browser.newPage()
  if (!url) throw new Error('Missing Share Link')
  await recipient.goto(url)
  const image = recipient.getByAltText('Published screenshot')
  await expect(image).toBeVisible()
  expect(
    await image.evaluate((el: HTMLImageElement) => {
      const canvas = document.createElement('canvas')
      const ctx = canvas.getContext('2d')
      if (!ctx) throw new Error('Canvas unavailable')
      ctx.drawImage(el, 0, 0)
      return Array.from(ctx.getImageData(10, 10, 1, 1).data)
    }),
  ).toEqual([0, 0, 0, 255])
  await expect(recipient.getByText('Download screenshot')).toHaveCount(0)
  const download = recipient.waitForEvent('download')
  await recipient.getByRole('button', { name: 'Download PDF' }).click()
  expect((await download).suggestedFilename()).toBe('report.pdf')
  await recipient.close()
})
