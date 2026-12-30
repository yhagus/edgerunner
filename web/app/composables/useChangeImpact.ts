import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Change impact suggestions and automatic check rules of the reviews of the open Project. */
export function useChangeImpact() {
  const api = useApi()
  const projectId = useProject().value.id
  const review = '/api/v1/projects/{projectId}/acceptance-reviews/{reviewId}'
  const pathOf = (reviewId: string) => ({ projectId, reviewId })

  return {
    projectId,
    readImpact: (reviewId: string) =>
      unwrap(
        api.GET(`${review}/change-impact`, {
          params: { path: pathOf(reviewId) },
        }),
      ),
    dismissImpact: (reviewId: string, id: string) =>
      api.DELETE(`${review}/change-impact/{id}`, {
        params: { path: { ...pathOf(reviewId), id } },
      }),
    listRules: (reviewId: string) =>
      unwrap(
        api.GET(`${review}/check-rules`, {
          params: { path: pathOf(reviewId) },
        }),
      ),
    createRule: (reviewId: string, body: Schemas['ChangeImpactServiceCreateCheckRuleBody']) =>
      unwrap(
        api.POST(`${review}/check-rules`, {
          params: { path: pathOf(reviewId) },
          body,
        }),
      ),
    revokeRule: (reviewId: string, id: string) =>
      unwrap(
        api.POST(`${review}/check-rules/{id}/revoke`, {
          params: { path: { ...pathOf(reviewId), id } },
          body: {},
        }),
      ),
    runChecks: (reviewId: string, criterionIds: string[]) =>
      unwrap(
        api.POST(`${review}/automatic-checks`, {
          params: { path: pathOf(reviewId) },
          body: { criterionIds },
        }),
      ),
  }
}
