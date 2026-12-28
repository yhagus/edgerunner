import { expect, test } from 'vitest'
import { parseReleases, previewNotes } from '../../app/utils/changelog'

test('keeps release order and nested notes, excluding unreleased changes', () => {
  expect(
    parseReleases('# Unreleased\nDraft\n# v1.1.0\n#### Fixes\n* Fixed\n## v1.0.0\nFirst'),
  ).toEqual([
    { title: 'v1.1.0', notes: '#### Fixes\n* Fixed' },
    { title: 'v1.0.0', notes: 'First' },
  ])
})

test('omits commit references only in the preview', () => {
  const text = 'Read [docs](https://example.org)'
  expect(
    previewNotes(text + ' – [abc1234](https://github.com/yhagus/edgerunner/commit/abc1234)'),
  ).toBe(text)
})

test('shows the notable changes without the detailed commit list', () => {
  const notes = '#### Notable changes\n\n* Added tests\n\n#### Tests\n* Commit details'
  expect(previewNotes(notes).trim()).toBe('* Added tests')
})
