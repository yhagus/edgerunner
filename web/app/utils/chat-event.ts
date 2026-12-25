import * as v from 'valibot'
import { takeoverEventEntries } from './takeover'

const activity = { turnId: v.string(), seq: v.number(), item: v.number() }

// Mirrors the table in "Chat Threads" in the README of the repository. The
// API's specification does not describe the events of a stream.
const eventSchemas = [
  /** The title, the settings or the active turn of the thread changed. */
  v.object({ type: v.literal('thread'), threadId: v.string() }),
  /** The status of a turn changed, or a queued turn began to wait for a runner. */
  v.object({
    type: v.literal('turn'),
    turnId: v.string(),
    number: v.number(),
    status: v.string(),
    waitingForRunnerSince: v.nullish(v.string(), null),
  }),
  v.object({ type: v.literal('text'), ...activity, text: v.string() }),
  v.object({
    type: v.literal('tool_call'),
    ...activity,
    name: v.string(),
    input: v.string(),
    inputTruncated: v.boolean(),
  }),
  v.object({
    type: v.literal('tool_result'),
    ...activity,
    status: v.string(),
    output: v.string(),
    outputTruncated: v.boolean(),
  }),
  v.object({ type: v.literal('notice'), ...activity, notice: v.string(), text: v.string() }),
  /** The browser that the agent explores with opened, can be watched, or closed. */
  v.object({ type: v.literal('preview'), testRunId: v.string(), state: v.string() }),
  /** Who has control of that browser changed, or whether the agent waits for them. */
  v.object({ type: v.literal('takeover'), testRunId: v.string(), ...takeoverEventEntries }),
  /** The thread is gone. Nothing follows. */
  v.object({ type: v.literal('deleted'), threadId: v.string() }),
] as const
const eventSchema = v.variant('type', eventSchemas)

/** Something that happened in a Chat Thread. */
export type ChatEvent = v.InferOutput<typeof eventSchema>
/** Something that a turn showed. `seq` counts these events of one turn from 1. */
export type ChatActivityEvent = Extract<ChatEvent, { seq: number }>
export type ChatTurnEvent = Extract<ChatEvent, { type: 'turn' }>
export type ChatTakeoverEvent = Extract<ChatEvent, { type: 'takeover' }>

export const chatEventTypes = eventSchemas.map(({ entries }) => entries.type.literal)
export const finalChatEventTypes: ChatEvent['type'][] = ['deleted']

/** Reads an event of the stream, or returns undefined for one that is not known here. */
export function chatEventOf(type: string, data: unknown): ChatEvent | undefined {
  if (typeof data !== 'object') return undefined
  const { success, output } = v.safeParse(eventSchema, { ...data, type })
  return success ? output : undefined
}
