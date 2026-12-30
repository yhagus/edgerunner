import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Completes the reviews of the open Project and follows up on them. */
export function useAcceptanceCompletion() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/acceptance-reviews/{id}'
  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    completeReview: (id: string, agreementRevision: number) =>
      unwrap(
        api.POST(`${base}/complete`, {
          params: { path: pathOf(id) },
          body: { agreementRevision },
        }),
      ),
    readSummary: (id: string) =>
      unwrap(api.GET(`${base}/summary`, { params: { path: pathOf(id) } })),
    createFollowUp: (
      id: string,
      body: Schemas['AcceptanceCompletionServiceCreateFollowUpReviewBody'],
    ) => unwrap(api.POST(`${base}/follow-ups`, { params: { path: pathOf(id) }, body })),
    listCommitments: (query: { page: number; limit: number }) =>
      unwrap(
        api.GET('/api/v1/projects/{projectId}/acceptance-commitments', {
          params: { path: { projectId }, query },
        }),
      ),
  }
}
