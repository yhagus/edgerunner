import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Records responsibilities and external decisions on the reviews of the open Project. */
export function useDecisions() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/acceptance-reviews/{id}'
  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    readDecisions: (reviewId: string) =>
      unwrap(api.GET(`${base}/decisions`, { params: { path: pathOf(reviewId) } })),
    assignResponsibility: (
      reviewId: string,
      body: Schemas['DecisionServiceAssignResponsibilityBody'],
    ) =>
      unwrap(
        api.POST(`${base}/responsibilities`, {
          params: { path: pathOf(reviewId) },
          body,
        }),
      ),
    revokeResponsibility: (reviewId: string, assignmentId: string) =>
      unwrap(
        api.POST(`${base}/responsibilities/{assignmentId}/revoke`, {
          params: { path: { ...pathOf(reviewId), assignmentId } },
          body: {},
        }),
      ),
    recordDecision: (reviewId: string, body: Schemas['DecisionServiceRecordDecisionBody']) =>
      unwrap(
        api.POST(`${base}/decisions`, {
          params: { path: pathOf(reviewId) },
          body,
        }),
      ),
  }
}
