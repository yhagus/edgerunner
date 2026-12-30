import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Reads progress and records QA's advice on the reviews and deliveries of the open Project. */
export function useProgress() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/acceptance-reviews/{id}'
  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    readProgress: (reviewId: string) =>
      unwrap(api.GET(`${base}/progress`, { params: { path: pathOf(reviewId) } })),
    /** No review selects every delivery line through its latest delivery. */
    readOverview: (reviewIds: string[]) =>
      unwrap(
        api.GET('/api/v1/projects/{projectId}/acceptance-overview', {
          params: { path: { projectId }, query: { reviewIds } },
        }),
      ),
    recommendReadiness: (
      reviewId: string,
      body: Schemas['ProgressServiceRecordReadinessRecommendationBody'],
    ) =>
      unwrap(
        api.POST(`${base}/readiness-recommendations`, {
          params: { path: pathOf(reviewId) },
          body,
        }),
      ),
  }
}
