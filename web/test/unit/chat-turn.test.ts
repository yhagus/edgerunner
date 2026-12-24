import { describe, expect, it } from 'vitest'
import { readableToolName, toolTarget } from '~/utils/chat-turn'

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
