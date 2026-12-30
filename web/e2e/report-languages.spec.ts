import { createHash } from 'node:crypto'
import type { APIRequestContext } from '@playwright/test'
import { createVerifiedReview } from './support/acceptance-reports'
import { createChatThread, createSharedAuthProfile } from './support/chats'
import { scriptRunner } from './support/runner'
import { createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'

/** As the API names a text of a report. */
function textId(source: string) {
  return createHash('sha256').update(source).digest('hex').slice(0, 32)
}

async function readJson(api: APIRequestContext, url: string) {
  const response = await api.get(url)
  expect(response.ok(), await response.text()).toBe(true)
  return response.json()
}

test('reads a draft in both languages and publishes no unreviewed machine translation', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const { project, reviewId } = await createVerifiedReview(adminApi)
  const base = `/api/v1/projects/${project.id}`
  const prepared = await engineerApi.post(`${base}/acceptance-reviews/${reviewId}/reports`, {
    data: { type: 'progress', template: 'detailed_verification', language: 'id' },
  })
  expect(prepared.ok(), await prepared.text()).toBe(true)
  const draft = await prepared.json()
  const reportPath = `${base}/acceptance-reports/${draft.id}`
  const selected = await engineerApi.patch(reportPath, {
    data: {
      version: draft.version,
      commentary: { summary: 'Invoicing works.' },
      evidence: { ids: [draft.evidenceCandidates[0].id] },
    },
  })
  expect(selected.ok(), await selected.text()).toBe(true)
  const official = await readJson(engineerApi, `${reportPath}?language=en`)

  const environment = await createTargetEnvironment(adminApi, project.id, {
    name: 'dev',
    isDefault: true,
  })
  const thread = await createChatThread(engineerApi, environment, 'Translate the report')
  const threadPath = `${base}/chat-threads/${thread.id}`
  const focused = await engineerApi.put(`${threadPath}/acceptance-focus`, { data: { reviewId } })
  expect(focused.ok(), await focused.text()).toBe(true)
  const authProfile = await createSharedAuthProfile(adminApi)
  const match = `translate ${draft.id}`
  await scriptRunner(stack.runnerDirectory, {
    match,
    turn: [
      {
        tool: {
          name: 'suggest_report_translations',
          input: {
            reportId: draft.id,
            language: 'id',
            translations: [{ id: textId('Issue invoices'), text: 'Terbitkan tagihan' }],
          },
        },
      },
      { text: 'Translated' },
    ],
  })
  const sent = await engineerApi.post(`${threadPath}/turns`, {
    data: { prompt: match, authProfileId: authProfile.id },
  })
  expect(sent.ok(), await sent.text()).toBe(true)
  await expect.poll(async () => (await readJson(engineerApi, threadPath)).activeTurn).toBeNull()

  const page = await signIn('qa_engineer', `/projects/${project.id}/user-acceptance/reports`)
  await page.getByRole('link', { name: draft.title }).click()
  await page.getByRole('tab', { name: 'Preview' }).click()
  const report = page.getByRole('article')
  const readiness = page.getByRole('status', { name: 'Publication readiness' })
  await expect(readiness).toContainText('Not ready for publication in Bahasa Indonesia')
  await expect(readiness).toContainText('Texts without a translation')

  // The same figures, references and decisions for every audience and language.
  const audiences = [
    ['Executive Summary', 'Ringkasan Eksekutif'],
    ['Business Acceptance', 'Penerimaan Bisnis'],
    ['Detailed Verification', 'Verifikasi Terperinci'],
  ] as const
  for (const [audience, indonesian] of audiences) {
    await page.getByRole('radio', { name: audience }).click()
    await page.getByRole('radio', { name: 'Bahasa Indonesia' }).click()
    await expect(report).toContainText(`Laporan Kemajuan · ${indonesian}`)
    await expect(report.getByRole('region', { name: 'Cakupan dan kemajuan' })).toContainText(
      'Kebutuhan yang Terpenuhi1 dari 1 (100%)',
    )
    await page.getByRole('radio', { name: 'English' }).click()
    await expect(report).toContainText(`Progress Report · ${audience}`)
    await expect(report.getByRole('region', { name: 'Scope and progress' })).toContainText(
      'Requirements Met1 of 1 (100%)',
    )
  }
  await expect(report).toContainText('FIN-1 Issue invoices')
  await expect(report).toContainText('Met on 6 Jan 2026')
  await page.getByRole('radio', { name: 'Bahasa Indonesia' }).click()
  await expect(report).toContainText('FIN-1 Terbitkan tagihan')
  await expect(report).toContainText('Terpenuhi pada 6 Jan 2026')

  await page.getByRole('tab', { name: 'Translations' }).click()
  const translations = page.getByRole('list', { name: 'Translations' }).getByRole('listitem')
  const title = translations.filter({ hasText: 'Issue invoices' })
  const summary = translations.filter({ hasText: 'Invoicing works.' })
  const field = (item: typeof title) =>
    item.getByRole('textbox', { name: 'Translation in Bahasa Indonesia' })
  const reviewed = title.getByRole('checkbox', { name: /checked this translation/ })
  await expect(title).toContainText('Machine translation, needs review')
  await reviewed.click()

  // The text changes elsewhere after it was read: that review cannot pass.
  const current = await readJson(engineerApi, reportPath)
  const changed = await engineerApi.patch(reportPath, {
    data: {
      version: current.version,
      translations: {
        language: 'id',
        edits: [{ id: textId('Issue invoices'), text: 'Kirim tagihan' }],
      },
    },
  })
  expect(changed.ok(), await changed.text()).toBe(true)
  await page.getByRole('button', { name: 'Save translations' }).click()
  await expect(page.getByRole('alert').filter({ hasText: 'Somebody else changed' })).toBeVisible()

  await page.reload()
  await page.getByRole('tab', { name: 'Translations' }).click()
  await expect(field(title)).toHaveValue('Kirim tagihan')
  await expect(title).toContainText('Machine translation, needs review')

  // A review is given to the text as it reads: a later correction undoes it.
  await reviewed.click()
  await field(title).fill('Terbitkan faktur')
  await expect(reviewed).not.toBeChecked()
  await reviewed.click()
  await field(summary).fill('Penagihan berfungsi.')
  await page.getByRole('button', { name: 'Save translations' }).click()
  await expect(page.getByText('Saved the translations', { exact: true })).toBeVisible()
  await expect(title).toContainText('Reviewed by')
  await expect(page.getByRole('tabpanel')).toContainText(
    'No translation in Bahasa Indonesia awaits review.',
  )

  await page.getByRole('tab', { name: 'Preview' }).click()
  await expect(report).toContainText('Penagihan berfungsi.')
  await expect(report).toContainText('FIN-1 Terbitkan faktur')

  const after = await readJson(engineerApi, `${reportPath}?language=en`)
  expect(after.content).toEqual(official.content)
  expect(after.commentary).toEqual(official.commentary)
})
