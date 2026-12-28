import { describe, expect, it } from 'vitest'
import { groupTurnItems, readableToolName, toolTarget } from '~/utils/chat-turn'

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

describe('retry notices', () => {
  const retry = { type: 'notice', notice: 'retry', text: 'unknown', tool: null }

  it('counts consecutive retries without changing the saved history', () => {
    const items = Array.from({ length: 10 }, () => ({ ...retry }))
    expect(groupTurnItems(items)).toEqual([{ ...retry, retryCount: 10 }])
    expect(items[0]).not.toHaveProperty('retryCount')
  })

  it('keeps the latest known reason and starts over after other activity', () => {
    const busy = { ...retry, text: 'overloaded' }
    const message = { type: 'text', text: 'Checking', notice: '', tool: null }
    expect(groupTurnItems([retry, busy, retry, message, retry])).toEqual([
      { ...busy, retryCount: 3 },
      message,
      { ...retry, retryCount: 1 },
    ])
  })
})
