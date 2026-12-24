import * as v from 'valibot'
import type { Schemas } from '~/api/api-client'

export type ChatThread = Schemas['ChatThreadView']

/** Wording for the codes that Chat Threads and their turns can answer with. */
export const chatErrors = {
  CHAT_THREAD_BUSY:
    'The agent is working in this Chat Thread. Wait until the turn is over, or cancel it.',
  CHAT_THREAD_IDLE: 'The turn is over already.',
  REPOSITORY_REFS_UNRESOLVED: 'The agent cannot read the code of every Tracked Repository:',
  AUTH_PROFILE_MODEL_NOT_ALLOWED: 'The Auth Profile no longer offers this model. Choose another.',
}

/** The API's limit, see api/chat/v1/chat_thread.proto. */
const titleLength = 200

export const chatTitleSchema = v.pipe(
  v.string(),
  v.trim(),
  v.maxLength(titleLength, `Use at most ${titleLength} characters`),
)

/** A thread has no title until a user names it or sends its first prompt. */
export function chatThreadTitle({ title }: Pick<ChatThread, 'title'>): string {
  return title || 'New Chat Thread'
}

export function chatThreadLink(projectId: string, threadId: string): string {
  return `/projects/${projectId}/chat/${threadId}`
}
