import type { Schemas } from '~/api/api-client'
import type { ChatActivityEvent } from './chat-event'

export type ChatTurn = Schemas['ChatTurnView']
export type ChatItem = Schemas['ChatItem']
export type ChatToolUse = Schemas['ChatToolUse']

/** Whether a turn waits or runs, so that nobody else can send one. */
export function isActiveTurn({ status }: Pick<ChatTurn, 'status'>): boolean {
  return status === 'queued' || status === 'running'
}

/** How far a turn has come. All ends are equally far. */
export function turnProgress(status: string): number {
  if (status === 'queued') return 0
  return status === 'running' ? 1 : 2
}

/** Adds what a live event says to the items of its turn. */
export function withActivity(turn: ChatTurn, event: ChatActivityEvent): ChatTurn {
  const items = [...turn.items]
  // Only when events were lost. The record of the turn fills the gap later.
  while (items.length < event.item) items.push(newItem({ type: 'text' }))
  items[event.item] = itemAfter(items[event.item], event)
  return { ...turn, items, itemsSeq: event.seq }
}

function itemAfter(item: ChatItem | undefined, event: ChatActivityEvent): ChatItem {
  const { type } = event
  if (type === 'text') return newItem({ type, text: (item?.text ?? '') + event.text })
  if (type === 'notice') return newItem({ type, text: event.text, notice: event.notice })
  if (type === 'tool_call') {
    const { name, input, inputTruncated } = event
    const tool = { name, input, inputTruncated, ...withoutResult }
    return newItem({ type: 'tool', tool })
  }
  const { status, output, outputTruncated } = event
  const call = item?.tool ?? { name: '', input: '', inputTruncated: false }
  return newItem({ type: 'tool', tool: { ...call, status, output, outputTruncated } })
}

const withoutResult = { status: 'running', output: '', outputTruncated: false }

function newItem(item: Pick<ChatItem, 'type'> & Partial<ChatItem>): ChatItem {
  return { text: '', tool: null, notice: '', ...item }
}
