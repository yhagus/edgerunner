import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** The selection of a Chat Thread and the coverage of the reviews of the open Project. */
export function useAcceptanceAssistance() {
  const api = useApi()
  const projectId = useProject().value.id
  const focus = '/api/v1/projects/{projectId}/chat-threads/{threadId}/acceptance-focus'
  const coverage = '/api/v1/projects/{projectId}/acceptance-reviews/{reviewId}/coverage'
  const threadPath = (threadId: string) => ({ projectId, threadId })
  const reviewPath = (reviewId: string) => ({ projectId, reviewId })

  return {
    projectId,
    readFocus: (threadId: string) =>
      unwrap(api.GET(focus, { params: { path: threadPath(threadId) } })),
    saveFocus: (
      threadId: string,
      body: Schemas['AcceptanceAssistanceServiceSetAcceptanceFocusBody'],
    ) => unwrap(api.PUT(focus, { params: { path: threadPath(threadId) }, body })),
    clearFocus: (threadId: string) => api.DELETE(focus, { params: { path: threadPath(threadId) } }),
    readCoverage: (reviewId: string) =>
      unwrap(api.GET(coverage, { params: { path: reviewPath(reviewId) } })),
    readCheckPlan: (reviewId: string, mode: CheckMode, businessAreaId: string) =>
      unwrap(
        api.GET('/api/v1/projects/{projectId}/acceptance-reviews/{reviewId}/check-plan', {
          params: {
            path: reviewPath(reviewId),
            query: { mode, businessAreaId: businessAreaId || undefined },
          },
        }),
      ),
    confirmCoverage: (reviewId: string, entryIds: string[]) =>
      unwrap(
        api.POST(`${coverage}/confirm`, {
          params: { path: reviewPath(reviewId) },
          body: { entryIds },
        }),
      ),
    dismissProposal: (reviewId: string, id: string) =>
      api.DELETE(`${coverage}/proposals/{id}`, {
        params: { path: { projectId, reviewId, id } },
      }),
  }
}
