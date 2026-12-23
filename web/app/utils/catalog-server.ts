import type { Schemas } from '~/api/api-client'

/** What a user typed for a parameter of an MCP Catalog entry. */
export interface ParameterDraft {
  parameter: Schemas['CatalogParameterView']
  text: string
  /** Asks to delete a saved value that cannot be shown. */
  deletesSaved: boolean
}

const listFormat = new Intl.ListFormat('en')

/** Reports that a value is saved which the API does not return, because it is secret. */
export function hasHiddenValue({
  hasValue,
  value,
}: Pick<Schemas['CatalogParameterView'], 'hasValue' | 'value'>): boolean {
  return hasValue && value === ''
}

/** The changes to send. A change without a value deletes the saved one. */
export function catalogValueChanges(drafts: ParameterDraft[]): Schemas['CatalogParameterValue'][] {
  return drafts.flatMap(({ parameter, text, deletesSaved }) => {
    const { name, value } = parameter
    if (text !== '') return text === value ? [] : [{ name, value: text }]
    const isCleared = value !== '' || (hasHiddenValue(parameter) && deletesSaved)
    return isCleared ? [{ name }] : []
  })
}

/** Why the server would not run even when the user switched it on. */
export function reasonsNotToRun({
  available,
  missingParameters,
}: Pick<Schemas['CatalogServerView'], 'available' | 'missingParameters'>): string[] {
  const reasons: string[] = []
  if (!available) reasons.push('An administrator disabled this entry.')
  if (missingParameters.length > 0) {
    reasons.push(`It needs a value for ${listFormat.format(missingParameters)}.`)
  }
  return reasons
}
