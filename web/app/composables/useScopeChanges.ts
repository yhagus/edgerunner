import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Reads and decides the Scope Changes of the reviews of the open Project. */
export function useScopeChanges() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/acceptance-reviews/{id}'
  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    listAgreements: (reviewId: string) =>
      unwrap(api.GET(`${base}/agreements`, { params: { path: pathOf(reviewId) } })),
    listScopeChanges: (reviewId: string) =>
      unwrap(api.GET(`${base}/scope-changes`, { params: { path: pathOf(reviewId) } })),
    proposeScopeChange: (
      reviewId: string,
      body: Schemas['AcceptanceReviewServiceProposeScopeChangeBody'],
    ) => unwrap(api.POST(`${base}/scope-changes`, { params: { path: pathOf(reviewId) }, body })),
    decideScopeChange: (
      reviewId: string,
      changeId: string,
      body: Schemas['AcceptanceReviewServiceDecideScopeChangeBody'],
    ) =>
      unwrap(
        api.POST(`${base}/scope-changes/{changeId}/decision`, {
          params: { path: { ...pathOf(reviewId), changeId } },
          body,
        }),
      ),
  }
}
