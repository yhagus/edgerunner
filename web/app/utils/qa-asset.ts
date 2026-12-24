import type { Schemas } from '~/api/api-client'
import { utf8Length } from './byte-size'

export type QaAssetCommit = Schemas['QaAssetCommit']

/** The API's limits, see api/project/v1/qa_asset.proto. */
export const maxAssetBytes = 1_048_576
export const maxAssetPathBytes = 512
export const maxAssetMessageLength = 500

/** Wording for the codes that a change of QA Assets can receive. */
export const qaAssetErrors = {
  QA_ASSET_CHANGED:
    'Somebody changed this file since you opened it. Look at the latest version, then decide again.',
  QA_ASSET_PATH_TAKEN:
    'This path is taken: there already is a file or folder, or a part of the path is a file. Choose another one.',
  QA_ASSET_LIMIT_REACHED:
    'This Project has the most QA Asset files possible. Delete files that are no longer needed, then try again.',
  QA_ASSET_NOTHING_TO_REVERT:
    'Nothing of this change is left in the latest version, so there is nothing to revert.',
  QA_ASSET_REVERT_CONFLICT:
    'Later commits changed the same places, so this change cannot be reverted as a whole. Nothing was changed. Edit these files by hand, or revert the later commits first:',
}

type EditableFile = Pick<
  Schemas['GetFileResponse'],
  'kind' | 'binary' | 'truncated' | 'content' | 'size'
>

/** Why saving an edit of the file would damage it, if so. */
export function editObstacle(file: EditableFile): string | undefined {
  if (file.kind !== 'file') return 'A symbolic link cannot be edited here.'
  if (file.binary) return 'Binary files cannot be edited here.'
  if (file.truncated) return 'This file is too large to edit here.'
  // The API replaces bytes that are not UTF-8, which changes the length.
  if (utf8Length(file.content) !== file.size) {
    return 'This file is not UTF-8 text, so it cannot be edited here.'
  }
  return undefined
}

/**
 * Where an editor must split a text into lines to give it back unchanged.
 * Windows line endings count only when the whole text has them.
 */
export function lineSeparatorOf(text: string): '\n' | '\r\n' {
  const hasOnlyWindowsLineEndings = text.includes('\n') && !/(?<!\r)\n/.test(text)
  return hasOnlyWindowsLineEndings ? '\r\n' : '\n'
}
