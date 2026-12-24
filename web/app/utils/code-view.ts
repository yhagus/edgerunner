import { HighlightStyle, LanguageDescription, syntaxHighlighting } from '@codemirror/language'
import type { Language } from '@codemirror/language'
import { languages } from '@codemirror/language-data'
import type { Extension } from '@codemirror/state'
import { EditorView, highlightSpecialChars } from '@codemirror/view'
import { tags } from '@lezer/highlight'

const colors = {
  keyword: readableColor('var(--ui-primary)'),
  text: readableColor('var(--ui-success)'),
  literal: readableColor('var(--ui-warning)'),
  type: readableColor('oklch(60% 0.2 300)'),
  invalid: readableColor('var(--ui-error)'),
}

// The variables of Nuxt UI follow the light and dark theme on their own.
const highlighting = HighlightStyle.define([
  { tag: tags.comment, color: 'var(--ui-text-muted)', fontStyle: 'italic' },
  { tag: [tags.meta, tags.processingInstruction], color: 'var(--ui-text-muted)' },
  { tag: [tags.keyword, tags.link, tags.url], color: colors.keyword },
  { tag: [tags.string, tags.regexp, tags.monospace, tags.inserted], color: colors.text },
  { tag: [tags.number, tags.bool, tags.null, tags.atom, tags.escape], color: colors.literal },
  {
    tag: [tags.typeName, tags.className, tags.namespace, tags.tagName, tags.attributeName],
    color: colors.type,
  },
  { tag: tags.definition(tags.variableName), color: 'var(--ui-text-highlighted)' },
  { tag: [tags.heading, tags.strong], color: 'var(--ui-text-highlighted)', fontWeight: '600' },
  { tag: tags.emphasis, fontStyle: 'italic' },
  { tag: [tags.deleted, tags.invalid], color: colors.invalid },
])

export const codeLineHeight = 20

const theme = EditorView.theme({
  '&': { backgroundColor: 'transparent', color: 'var(--ui-text)', fontSize: '0.75rem' },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': { fontFamily: 'var(--font-mono)', lineHeight: `${codeLineHeight}px` },
  '.cm-content': { padding: '0', caretColor: 'var(--ui-text-highlighted)' },
  '.cm-line': { padding: '0 0.75rem' },
  '.cm-gutters': {
    backgroundColor: 'var(--ui-bg)',
    color: 'var(--ui-text-muted)',
    borderInlineEnd: '1px solid var(--ui-border)',
  },
  '.cm-lineNumbers .cm-gutterElement': { padding: '0 0.5rem', minWidth: '2.5rem' },
})

/** Direction overrides that CodeMirror does not mark by itself. They can disguise code. */
const moreSpecialCharacters = /[\u202a-\u202c\u2068]/

/** The look of read-only code, the same wherever it appears. */
export const codeAppearance: Extension = [
  theme,
  syntaxHighlighting(highlighting),
  highlightSpecialChars({ addSpecialChars: moreSpecialCharacters }),
]

/**
 * Downloads the language of a file by its name. Without one, or when the
 * download fails, the code stays readable as plain text.
 */
export async function loadLanguage(path: string): Promise<Language | undefined> {
  const filename = path.slice(path.lastIndexOf('/') + 1)
  const description = LanguageDescription.matchFilename(languages, filename)
  // Only the language: its editing features have no place in a viewer.
  const support = await description?.load().catch(() => undefined)
  return support?.language
}
