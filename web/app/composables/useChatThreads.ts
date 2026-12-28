import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

const threadsPerPage = 50
const turnsPerPage = 20

/** Reads and changes the Chat Threads of the open Project. */
export function useChatThreads() {
  const api = useApi()
  const projectId = useProject().value.id
  const path = { projectId }
  const base = '/api/v1/projects/{projectId}/chat-threads'

  return {
    projectId,
    listThreads: (pageToken?: string) =>
      unwrap(api.GET(base, { params: { path, query: { limit: threadsPerPage, pageToken } } })),
    readThread: (id: string) =>
      unwrap(api.GET(`${base}/{id}`, { params: { path: { projectId, id } } })),
    createThread: (body: Schemas['ChatThreadServiceCreateChatThreadBody']) =>
      unwrap(api.POST(base, { params: { path }, body })),
    renameThread: (id: string, title: string) =>
      unwrap(api.PATCH(`${base}/{id}`, { params: { path: { projectId, id } }, body: { title } })),
    deleteThread: (id: string) =>
      api.DELETE(`${base}/{id}`, { params: { path: { projectId, id } } }),
    /** Returns the newest turns, or older ones with the token of the previous page. */
    listTurns: (threadId: string, pageToken?: string) =>
      unwrap(
        api.GET(`${base}/{threadId}/turns`, {
          params: { path: { projectId, threadId }, query: { limit: turnsPerPage, pageToken } },
        }),
      ),
    readTurn: (threadId: string, id: string, includeAttachments = false) =>
      unwrap(
        api.GET(`${base}/{threadId}/turns/{id}`, {
          params: {
            path: { projectId, threadId, id },
            query: includeAttachments ? { includeAttachments } : {},
          },
        }),
      ),
    sendPrompt: (threadId: string, body: Schemas['ChatThreadServiceCreateChatTurnBody']) =>
      unwrap(
        api.POST(`${base}/{threadId}/turns`, { params: { path: { projectId, threadId } }, body }),
      ),
    cancelTurn: (id: string, turnId: string) =>
      unwrap(
        api.POST(`${base}/{id}/cancel`, {
          params: { path: { projectId, id } },
          body: { turnId },
        }),
      ),
    createEventLink: (id: string) =>
      unwrap(
        api.POST(`${base}/{id}/event-links`, { params: { path: { projectId, id } }, body: {} }),
      ),
  }
}
