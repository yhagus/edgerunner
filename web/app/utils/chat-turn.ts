import type { Schemas } from '~/api/api-client'
import type { ChatActivityEvent } from './chat-event'

export type ChatTurn = Schemas['ChatTurnView']
export type ChatItem = Schemas['ChatItem']
export type ChatToolUse = Schemas['ChatToolUse']

/** Group consecutive tools and retries for display without changing event indexes. */
export function groupTurnItems(items: ChatItem[]) {
  const groups: ((ChatItem & { retryCount?: number }) | ChatToolUse[])[] = []
  for (const item of items) {
    const previous = groups.at(-1)
    if (item.type === 'notice' && item.notice === 'retry') {
      if (!Array.isArray(previous) && previous?.retryCount) {
        previous.retryCount++
        if (item.text && item.text !== 'unknown') previous.text = item.text
      } else groups.push({ ...item, retryCount: 1 })
    } else if (!item.tool) groups.push(item)
    else if (Array.isArray(previous)) previous.push(item.tool)
    else groups.push([item.tool])
  }
  return groups
}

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

/** Headlines for the codes of internal/biz/chat.go that are more than a failure. */
export const failureTitles: Record<string, string> = {
  TIMED_OUT: 'This turn took too long',
  INTERRUPTED: 'This turn was interrupted',
  RUNNER_LOST: 'This turn was interrupted',
  MAX_TURNS: 'The agent stopped at a limit',
  MAX_BUDGET: 'The agent stopped at a limit',
}

/** Why a file that the agent wrote is no QA Asset. */
export const skipReasons: Record<string, string> = {
  not_regular: 'not a regular file',
  too_large: 'too large',
  invalid_path: 'the path is not allowed',
  unreadable: 'could not be read',
}

/** Names a tool for people: "mcp__platform__git_log" is "git_log (platform)". */
export function readableToolName(name: string): string {
  const [, server, tool] = /^mcp__(.+?)__(.+)$/.exec(name) ?? []
  return server && tool ? `${tool} (${server})` : name
}

/** The inputs that say best what a tool works on, the most telling first. */
const telling = ['file_path', 'path', 'pattern', 'url', 'query', 'command', 'skill', 'description']

/** Finds what a tool works on, such as the file it reads. */
export function toolTarget(input: string): string | undefined {
  const values = parsedObject(input)
  const names = [...telling, ...Object.keys(values)]
  return names.map((name) => values[name]).find((value) => typeof value === 'string')
}

/** Lays out JSON over several lines. Other text stays as it is. */
export function formattedJson(text: string): string {
  try {
    return JSON.stringify(JSON.parse(text), null, 2)
  } catch {
    return text
  }
}

function parsedObject(text: string): Record<string, unknown> {
  try {
    const value: unknown = JSON.parse(text)
    return typeof value === 'object' && value !== null ? { ...value } : {}
  } catch {
    return {}
  }
}
