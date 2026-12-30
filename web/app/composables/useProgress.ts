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
    /** Without `at`, as it is now. */
    readProgress: (reviewId: string, at?: string) =>
      unwrap(api.GET(`${base}/progress`, { params: { path: pathOf(reviewId), query: { at } } })),
    /** Without `from`, since the review began; without `to`, until now. */
    readTrend: (reviewId: string, period: { from?: string; to?: string }) =>
      unwrap(api.GET(`${base}/trend`, { params: { path: pathOf(reviewId), query: period } })),
    readDeliveryPlans: (reviewId: string) =>
      unwrap(api.GET(`${base}/plan`, { params: { path: pathOf(reviewId) } })),
    recordDeliveryPlan: (
      reviewId: string,
      body: Schemas['ProgressServiceRecordDeliveryPlanBody'],
    ) => unwrap(api.POST(`${base}/plan`, { params: { path: pathOf(reviewId) }, body })),
    /** No review selects every delivery line through its latest delivery. */
    readOverview: (reviewIds: string[], at?: string) =>
      unwrap(
        api.GET('/api/v1/projects/{projectId}/acceptance-overview', {
          params: { path: { projectId }, query: { reviewIds, at } },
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
