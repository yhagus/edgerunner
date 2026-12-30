import type { Schemas } from '~/api/api-client'
import { reportTypeLabel } from './acceptance-report'
import type { ScreenshotMask } from './screenshot-mask'

export type ReportMediaCandidate = Schemas['ReportMediaCandidate']
export type SelectedReportMedia = Schemas['ReportMedia']
export type ReportEdition = Schemas['ReportEdition']

/** What `UpdateReport` takes of a selected screenshot or recording. */
type MediaItem = Schemas['ReportMediaItem']

export interface ReportMediaRow extends ReportMediaCandidate {
  selected: SelectedReportMedia | undefined
}

function isSameMedia(
  a: { id: string; evidenceId: string },
  b: { id: string; evidenceId: string },
): boolean {
  return a.id === b.id && a.evidenceId === b.evidenceId
}

/**
 * What the evidence of a draft can show, each with its selection. Selected media
 * that the evidence no longer has is listed too, so that it can be omitted.
 */
export function reportMediaRows(
  candidates: ReportMediaCandidate[],
  selection: SelectedReportMedia[],
): ReportMediaRow[] {
  const offered = candidates.map((candidate) => ({
    ...candidate,
    selected: selection.find((selected) => isSameMedia(selected, candidate)),
  }))
  const gone = selection
    .filter((selected) => !candidates.some((candidate) => isSameMedia(selected, candidate)))
    .map((selected) => ({
      id: selected.id,
      evidenceId: selected.evidenceId,
      kind: selected.kind,
      name: 'Removed file',
      available: false,
      selected,
    }))
  return [...offered, ...gone]
}

function toItem({ id, evidenceId, masks }: SelectedReportMedia): MediaItem {
  return { id, evidenceId, masks }
}

/** The selection with `media` added, or omitted when it was selected. */
export function toggledMedia(
  selection: SelectedReportMedia[],
  media: { id: string; evidenceId: string },
): MediaItem[] {
  const others = selection.filter((selected) => selected.id !== media.id)
  const items = others.map(toItem)
  if (others.length < selection.length) return items
  return [...items, { id: media.id, evidenceId: media.evidenceId, masks: [] }]
}

/** The selection with the redactions of one screenshot replaced. */
export function maskedMedia(
  selection: SelectedReportMedia[],
  mediaId: string,
  masks: ScreenshotMask[],
): MediaItem[] {
  return selection.map((selected) =>
    selected.id === mediaId ? { ...toItem(selected), masks } : toItem(selected),
  )
}

export function editionLabel({
  type,
  reference,
  number,
}: Pick<ReportEdition, 'type' | 'reference' | 'number'>): string {
  return `${reference || reportTypeLabel(type)}, revision ${number}`
}
