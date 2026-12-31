import { describe, expect, it } from 'vitest'
import { chatEventOf } from '~/utils/chat-event'
import type { ChatTurn } from '~/utils/chat-turn'
import { applyChatEvent, emptyHistory, mergeTurns } from '~/utils/turn-history'
import type { TurnHistory } from '~/utils/turn-history'

const user = { id: 'u1', name: 'Quinn' }

function turnRecord(changes: Partial<ChatTurn> = {}): ChatTurn {
  return {
    id: 't1',
    threadId: 'thread',
    number: 1,
    status: 'running',
    failure: null,
    waitingForRunnerSince: null,
    slowMotionMs: 0,
    user,
    prompt: 'Check the cart',
    targetEnvironmentId: 'e1',
    targetEnvironmentName: 'dev',
    repositories: [],
    attachments: [],
    authProfileId: '',
    model: 'claude',
    items: [],
    itemsSeq: 0,
    itemsTruncated: false,
    usage: {
      inputTokens: 0,
      outputTokens: 0,
      cacheCreationTokens: 0,
      cacheReadTokens: 0,
      modelCalls: 0,
      costUsd: 0,
      costKnown: true,
      durationMs: 0,
      modelDurationMs: 0,
    },
    assets: {
      status: '',
      commitSha: '',
      conflicts: [],
      conflictsTotal: 0,
      skipped: [],
      skippedTotal: 0,
      workspaceId: '',
    },
    createdAt: '2026-12-24T10:00:00Z',
    startedAt: null,
    endedAt: null,
    ...changes,
  }
}

const textItem = (text: string) => ({ type: 'text', text, tool: null, notice: '' })

/** Applies events as they arrive from the stream. */
function receive(history: TurnHistory, ...events: [type: string, data: object][]): TurnHistory {
  return events.reduce((current, [type, data]) => {
    const event = chatEventOf(type, data)
    if (!event) throw new Error(`not an event: ${type}`)
    return applyChatEvent(current, event)
  }, history)
}

const text = (seq: number, item: number, piece: string): [string, object] => [
  'text',
  { turnId: 't1', seq, item, text: piece },
]
const status = (name: string, number = 1): [string, object] => [
  'turn',
  { turnId: `t${number}`, number, status: name, user },
]

function textsOf({ turns }: TurnHistory): string[] {
  return turns.flatMap(({ items }) => items.map((item) => item.text))
}

describe('activity of a turn', () => {
  it('grows passages and adds tool calls with their results', () => {
    const tool = { turnId: 't1', item: 1 }
    const { turns } = receive(
      mergeTurns(emptyHistory, [turnRecord()]),
      text(1, 0, 'Let me '),
      text(2, 0, 'look.'),
      ['tool_call', { ...tool, seq: 3, name: 'Read', input: '{}', inputTruncated: false }],
      [
        'tool_result',
        { ...tool, seq: 4, status: 'succeeded', output: 'code', outputTruncated: true },
      ],
      ['notice', { turnId: 't1', seq: 5, item: 2, notice: 'retry', text: 'Trying again' }],
      text(6, 3, 'Done.'),
    )

    expect(turns[0]?.items).toEqual([
      textItem('Let me look.'),
      {
        type: 'tool',
        text: '',
        notice: '',
        tool: {
          name: 'Read',
          input: '{}',
          inputTruncated: false,
          status: 'succeeded',
          output: 'code',
          outputTruncated: true,
        },
      },
      { type: 'notice', text: 'Trying again', notice: 'retry', tool: null },
      textItem('Done.'),
    ])
  })

  it('ignores what the loaded turn already has', () => {
    const loaded = turnRecord({ items: [textItem('Hello')], itemsSeq: 2 })
    const history = receive(
      mergeTurns(emptyHistory, [loaded]),
      text(1, 0, 'Hel'),
      text(2, 0, 'lo'),
      text(3, 0, ' world'),
      text(3, 0, ' world'),
    )

    expect(textsOf(history)).toEqual(['Hello world'])
  })

  it('waits for the record of the turn when events are missing', () => {
    const before = receive(
      mergeTurns(emptyHistory, [turnRecord()]),
      text(1, 0, 'a'),
      text(4, 0, 'd'),
    )
    expect(textsOf(before)).toEqual(['a'])
    expect([...before.awaited.keys()]).toEqual(['t1'])

    const record = turnRecord({ items: [textItem('abc')], itemsSeq: 3 })
    const after = mergeTurns(before, [record])
    expect(textsOf(after)).toEqual(['abcd'])
    expect(after.awaited.size).toBe(0)
  })

  it('keeps newer text when a slower answer arrives', () => {
    const history = receive(
      mergeTurns(emptyHistory, [turnRecord()]),
      text(1, 0, 'a'),
      text(2, 0, 'b'),
    )
    const slow = turnRecord({ items: [textItem('a')], itemsSeq: 1 })

    expect(textsOf(mergeTurns(history, [slow]))).toEqual(['ab'])
  })

  it('asks for the folders of the repositories, which are only known once the turn runs', () => {
    const repository = {
      repositoryId: 'r1',
      repositoryName: 'Shop',
      folder: '',
      ref: 'main',
      source: 'mapping',
      commit: 'c1',
    }
    const history = receive(
      mergeTurns(emptyHistory, [turnRecord({ repositories: [repository] })]),
      text(1, 0, 'See shop/a.ts:1'),
    )

    expect(textsOf(history)).toEqual(['See shop/a.ts:1'])
    expect([...history.awaited.keys()]).toEqual(['t1'])
  })
})

describe('turns of a thread', () => {
  it('holds back what a new turn does until its record is loaded', () => {
    const first = turnRecord({ status: 'completed' })
    const before = receive(mergeTurns(emptyHistory, [first]), status('queued', 2), [
      'text',
      { turnId: 't2', seq: 1, item: 0, text: 'Hi' },
    ])
    expect(before.turns).toHaveLength(1)
    expect([...before.awaited.keys()]).toEqual(['t2'])

    const after = mergeTurns(before, [turnRecord({ id: 't2', number: 2 })])
    expect(after.turns.map(({ number }) => number)).toEqual([1, 2])
    expect(textsOf(after)).toEqual(['Hi'])
  })

  it('asks for a turn again only when its status moved on', () => {
    const running = mergeTurns(emptyHistory, [turnRecord()])

    expect(receive(running, status('queued'), status('running')).awaited.size).toBe(0)
    expect([...receive(running, status('failed')).awaited.keys()]).toEqual(['t1'])
  })

  it('knows since when a queued turn waits, even when an older record arrives late', () => {
    const queued = turnRecord({ status: 'queued' })
    const since = '2026-12-24T10:00:05Z'
    const waiting = receive(mergeTurns(emptyHistory, [queued]), [
      'turn',
      { turnId: 't1', number: 1, status: 'queued', user, waitingForRunnerSince: since },
    ])

    expect(waiting.turns[0]?.waitingForRunnerSince).toBe(since)
    expect(mergeTurns(waiting, [queued]).turns[0]?.waitingForRunnerSince).toBe(since)
  })

  it('ignores the replayed past of turns that are not loaded', () => {
    const history = receive(
      mergeTurns(emptyHistory, [turnRecord({ id: 't9', number: 9 })]),
      status('completed', 3),
      ['text', { turnId: 't3', seq: 1, item: 0, text: 'Old' }],
    )

    expect(history.awaited.size).toBe(0)
    expect(history.turns).toHaveLength(1)
  })

  it('never lets a turn that ended run again', () => {
    const ended = mergeTurns(emptyHistory, [turnRecord({ status: 'completed' })])

    expect(mergeTurns(ended, [turnRecord({ status: 'running' })]).turns[0]?.status).toBe(
      'completed',
    )
  })
})

describe('chatEventOf', () => {
  it.each([
    ['text', { turnId: 't1' }],
    ['text', 'nonsense'],
    ['something_new', { turnId: 't1' }],
  ])('drops %s events that it cannot read (%j)', (type, data) => {
    expect(chatEventOf(type, data)).toBeUndefined()
  })
})
