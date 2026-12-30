import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { createVerifiedReview } from './support/acceptance-reports'
import { expect, test } from './support/test'

async function read(api: APIRequestContext, url: string) {
  const response = await api.get(url)
  expect(response.ok(), await response.text()).toBe(true)
  return response.json()
}

/** A white picture, as the base64 of a PNG. */
async function whitePicture(page: Page) {
  return page.evaluate(() => {
    const canvas = document.createElement('canvas')
    canvas.width = 200
    canvas.height = 100
    const context = canvas.getContext('2d')
    if (!context) throw new Error('Canvas unavailable')
    context.fillStyle = 'white'
    context.fillRect(0, 0, canvas.width, canvas.height)
    return canvas.toDataURL('image/png').replace('data:image/png;base64,', '')
  })
}

async function colourAt(image: Locator, x: number, y: number) {
  return image.evaluate(
    (element, point) => {
      if (!(element instanceof HTMLImageElement)) throw new Error('Not an image')
      const canvas = document.createElement('canvas')
      canvas.width = element.naturalWidth
      canvas.height = element.naturalHeight
      const context = canvas.getContext('2d')
      if (!context) throw new Error('Canvas unavailable')
      context.drawImage(element, 0, 0)
      return Array.from(context.getImageData(point.x, point.y, 1, 1).data)
    },
    { x, y },
  )
}

async function redactTopLeft(page: Page, image: Locator) {
  await image.scrollIntoViewIfNeeded()
  const box = await image.boundingBox()
  if (!box) throw new Error('Missing image')
  await page.mouse.move(box.x + 1, box.y + 1)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 4, box.y + box.height / 4)
  await page.mouse.up()
}

const black = [0, 0, 0, 255]
const white = [255, 255, 255, 255]

test('reviews evidence and issues corrected editions that keep the earlier one', async ({
  adminApi,
  signIn,
}) => {
  const page = await signIn('qa_engineer', '/projects')
  const { project, reviewId, attemptId } = await createVerifiedReview(adminApi, {
    files: [{ name: 'invoice.png', data: await whitePicture(page) }],
  })
  const base = `/api/v1/projects/${project.id}`
  const review = `${base}/acceptance-reviews/${reviewId}`
  const completed = await adminApi.post(`${review}/complete`, { data: { agreementRevision: 1 } })
  expect(completed.ok(), await completed.text()).toBe(true)
  const original = await read(adminApi, `${review}/summary`)

  const prepared = await adminApi.post(`${review}/reports`, { data: { type: 'acceptance' } })
  expect(prepared.ok(), await prepared.text()).toBe(true)
  const draft = await prepared.json()
  const draftUrl = `${base}/acceptance-reports/${draft.id}`
  const patch = async (fields: Record<string, unknown>) => {
    const { version } = await read(adminApi, draftUrl)
    const response = await adminApi.patch(draftUrl, { data: { version, ...fields } })
    expect(response.ok(), await response.text()).toBe(true)
  }
  await patch({
    evidence: { ids: [attemptId] },
    commentary: {
      summary: 'See https://intranet.example.com/secret',
      businessImpact: '',
      risks: '',
      nextActions: '',
    },
  })

  await page.goto(`/projects/${project.id}/user-acceptance/reports/${draft.id}`)
  await page.getByRole('tab', { name: 'Review and issue' }).click()
  const obstacles = page.getByRole('list', { name: 'Before this can be issued' })
  const issue = page.getByRole('button', { name: 'Issue revision' })
  const hasRead = page.getByRole('checkbox', { name: 'I have read the previewed content' })
  await expect(page.getByRole('list', { name: 'Sensitive text checks' })).toContainText(
    'Remove sensitive text',
  )
  await page.getByRole('textbox', { name: 'Reason for this revision' }).fill('First issue')
  await hasRead.click()
  await expect(issue).toBeDisabled()

  await page.getByRole('tab', { name: 'Edit' }).click()
  await page.getByRole('textbox', { name: 'Summary' }).fill('Invoicing works.')
  await page.getByRole('button', { name: 'Save draft' }).click()
  await expect(page.getByText('Saved the draft', { exact: true })).toBeVisible()
  await page.getByRole('tab', { name: 'Review and issue' }).click()

  await page.getByRole('checkbox', { name: 'Include invoice.png' }).click()
  const screenshot = page.getByRole('img', { name: 'Screenshot for redaction' })
  await expect(screenshot).toBeVisible()
  await expect(obstacles).toContainText('Confirm every screenshot and recording.')
  await redactTopLeft(page, screenshot)
  await expect(page.getByRole('button', { name: 'Remove redactions' })).toBeVisible()
  await expect.poll(() => colourAt(screenshot, 10, 10)).toEqual(black)
  expect(await colourAt(screenshot, 150, 80)).toEqual(white)
  await page.getByRole('button', { name: 'Confirm this file is safe to issue' }).click()
  await expect(page.getByText('Reviewed by Quinn')).toBeVisible()

  await page.getByRole('textbox', { name: 'Reason for this revision' }).fill('First issue')
  await hasRead.click()
  await expect(issue).toBeEnabled()

  // Somebody edits the draft after it was read: that approval is of other content.
  await patch({
    commentary: {
      summary: 'Invoicing works well.',
      businessImpact: '',
      risks: '',
      nextActions: '',
    },
  })
  await issue.click()
  await expect(page.getByRole('alert')).toContainText('Somebody else changed this draft')
  await expect(hasRead).not.toBeChecked()
  const preview = page.getByRole('region', { name: 'Recipient preview' })
  await expect(preview).toContainText('Invoicing works well.')
  await hasRead.click()
  await issue.click()

  await expect(page.getByRole('heading', { name: 'AR-0001, revision 1' })).toBeVisible()
  await expect(page.getByRole('article')).toContainText('Invoicing works well.')
  const issuedPicture = page.getByRole('article').getByRole('img', { name: /FIN-1 Issue invoices/ })
  await expect.poll(() => colourAt(issuedPicture, 10, 10)).toEqual(black)
  const firstId = page.url().split('/').at(-1)
  const editions = `${base}/acceptance-report-editions`
  const first = await read(adminApi, `${editions}/${firstId}`)

  // A correction, as a translation of the summary into the report's own language.
  await page.goto(`/projects/${project.id}/user-acceptance/reports/${draft.id}`)
  await page.getByRole('tab', { name: 'Translations' }).click()
  const entry = page
    .getByRole('list', { name: 'Translations' })
    .getByRole('listitem')
    .filter({ hasText: 'Invoicing works well.' })
  await entry.getByRole('textbox').fill('Invoicing works, apart from credit notes.')
  await page.getByRole('button', { name: 'Save translations' }).click()
  await expect(page.getByText('Saved the translations', { exact: true })).toBeVisible()
  await page.getByRole('tab', { name: 'Review and issue' }).click()
  await expect(preview).toContainText('apart from credit notes')
  await page.getByRole('textbox', { name: 'Reason for this revision' }).fill('Named the gap')
  await hasRead.click()
  await issue.click()
  await expect(page.getByRole('heading', { name: 'AR-0001, revision 2' })).toBeVisible()
  await expect(page.getByText('Reason: Named the gap')).toBeVisible()

  const secondId = page.url().split('/').at(-1)
  const second = await read(adminApi, `${editions}/${secondId}`)
  expect(second.content.commentary.summary).toBe('Invoicing works, apart from credit notes.')
  expect(await read(adminApi, `${editions}/${firstId}`)).toEqual(first)
  expect(await read(adminApi, `${review}/summary`)).toEqual(original)

  const viewer = await signIn('viewer', `/projects/${project.id}/user-acceptance/reports`)
  await viewer.getByRole('link', { name: 'Issued revisions' }).click()
  await viewer.getByRole('link', { name: 'AR-0001, revision 1' }).click()
  await expect(viewer.getByRole('article')).toContainText('Invoicing works well.')
})
