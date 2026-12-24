import { describe, expect, it } from 'vitest'
import { durationText, readableToolName, toolTarget } from '~/utils/chat-turn'

describe('tools', () => {
  it('names the MCP server behind the tool', () => {
    expect(readableToolName('Read')).toBe('Read')
    expect(readableToolName('mcp__platform__git_log')).toBe('git_log (platform)')
  })

  it.each([
    ['{"limit":5,"note":"x","file_path":"src/a.ts"}', 'src/a.ts'],
    ['{"limit":5,"repository":"shop"}', 'shop'],
    ['{"limit":5}', undefined],
    ['', undefined],
    ['null', undefined],
  ])('finds what %s works on', (input, target) => {
    expect(toolTarget(input)).toBe(target)
  })
})

it.each([
  [420, '0.4 s'],
  [12_300, '12 s'],
  [59_900, '1 min 0 s'],
  [185_000, '3 min 5 s'],
])('words %i milliseconds as %s', (milliseconds, text) => {
  expect(durationText(milliseconds)).toBe(text)
})
