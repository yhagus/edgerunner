import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Reads and changes the Acceptance Reviews of the open Project. */
export function useAcceptanceReviews() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/acceptance-reviews'
  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    listReviews: (query: { page: number; limit: number }) =>
      unwrap(api.GET(base, { params: { path: { projectId }, query } })),
    readReview: (id: string) => unwrap(api.GET(`${base}/{id}`, { params: { path: pathOf(id) } })),
    createReview: (body: Schemas['AcceptanceReviewServiceCreateAcceptanceReviewBody']) =>
      unwrap(api.POST(base, { params: { path: { projectId } }, body })),
    updateReview: (
      id: string,
      body: Schemas['AcceptanceReviewServiceUpdateAcceptanceReviewBody'],
    ) => unwrap(api.PATCH(`${base}/{id}`, { params: { path: pathOf(id) }, body })),
    addRequirements: (
      id: string,
      body: Schemas['AcceptanceReviewServiceAddAcceptanceReviewRequirementsBody'],
    ) => unwrap(api.POST(`${base}/{id}/requirements`, { params: { path: pathOf(id) }, body })),
    confirmReview: (id: string, draftVersion: number) =>
      unwrap(
        api.POST(`${base}/{id}/confirm`, {
          params: { path: pathOf(id) },
          body: { draftVersion },
        }),
      ),
  }
}
