import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Reads and records delivery and evidence of the reviews of the open Project. */
export function useVerification() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/acceptance-reviews/{id}'
  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    readVerification: (reviewId: string) =>
      unwrap(api.GET(`${base}/verification`, { params: { path: pathOf(reviewId) } })),
    recordDelivery: (
      reviewId: string,
      body: Schemas['VerificationServiceRecordDeliveryUpdateBody'],
    ) =>
      unwrap(
        api.POST(`${base}/delivery-updates`, {
          params: { path: pathOf(reviewId) },
          body,
        }),
      ),
    recordAttempt: (
      reviewId: string,
      body: Schemas['VerificationServiceRecordVerificationAttemptBody'],
    ) =>
      unwrap(
        api.POST(`${base}/verification-attempts`, {
          params: { path: pathOf(reviewId) },
          body,
        }),
      ),
    confirmAttempts: (
      reviewId: string,
      body: Schemas['VerificationServiceConfirmVerificationAttemptsBody'],
    ) =>
      unwrap(
        api.POST(`${base}/verification-attempts/confirm`, {
          params: { path: pathOf(reviewId) },
          body,
        }),
      ),
    rejectAttempts: (
      reviewId: string,
      body: Schemas['VerificationServiceRejectVerificationAttemptsBody'],
    ) =>
      unwrap(
        api.POST(`${base}/verification-attempts/reject`, {
          params: { path: pathOf(reviewId) },
          body,
        }),
      ),
    reconfirmEvidence: (
      reviewId: string,
      body: Schemas['VerificationServiceReconfirmEvidenceBody'],
    ) =>
      unwrap(
        api.POST(`${base}/verification-attempts/reconfirm`, {
          params: { path: pathOf(reviewId) },
          body,
        }),
      ),
    requireReverification: (
      reviewId: string,
      body: Schemas['VerificationServiceRequireReverificationBody'],
    ) =>
      unwrap(
        api.POST(`${base}/reverifications`, {
          params: { path: pathOf(reviewId) },
          body,
        }),
      ),
    readFile: (reviewId: string, attemptId: string, fileId: string) =>
      unwrap(
        api.GET(`${base}/verification-attempts/{attemptId}/files/{fileId}`, {
          params: { path: { ...pathOf(reviewId), attemptId, fileId } },
        }),
      ),
  }
}
