import type { Schemas } from '~/api/api-client'

export type ReportTranslation = Schemas['ReportTranslation']

type Reviewable = Pick<ReportTranslation, 'id' | 'text' | 'origin' | 'reviewRequired'>

/** What a user typed and read, by the id of the text. */
export interface TranslationInput {
  edits: Record<string, string>
  /** The translation as it read when the user marked it as reviewed. */
  readTexts: Record<string, string>
}

/** The API's limit, see api/project/v1/acceptance_report.proto. */
export const translationLimit = 8000

export function translationValue({ id, text }: Reviewable, { edits }: TranslationInput): string {
  return edits[id] ?? text
}

/** Whether a user has to read the machine translation that `value` is, or is now. */
export function needsReview(entry: Reviewable, value: string): boolean {
  if (entry.origin !== 'machine' || value.trim() === '') return false
  return entry.reviewRequired || value.trim() !== entry.text
}

/** A review holds only for the text that was read: a later change undoes it. */
export function isMarkedReviewed(entry: Reviewable, input: TranslationInput): boolean {
  return input.readTexts[entry.id] === translationValue(entry, input)
}

/** The corrections and reviews to save, or nothing if there are none. */
export function translationPatch(translations: Reviewable[], input: TranslationInput) {
  const edits = translations
    .map((entry) => ({ entry, text: translationValue(entry, input).trim() }))
    .filter(({ entry, text }) => text !== entry.text)
    .map(({ entry, text }) => ({ id: entry.id, text }))
  const reviewedIds = translations
    .filter((entry) => needsReview(entry, translationValue(entry, input)))
    .filter((entry) => isMarkedReviewed(entry, input))
    .map(({ id }) => id)
  if (edits.length === 0 && reviewedIds.length === 0) return undefined
  return { edits, reviewedIds }
}

/** What the agent is asked to translate a draft. */
export function translateReportRequest(reportId: string, language: string): string {
  const name = language === 'id' ? 'Bahasa Indonesia' : 'English'
  return `Translate the business texts of report draft ${reportId} into ${name}: read them with get_report_texts and suggest translations with suggest_report_translations.`
}
