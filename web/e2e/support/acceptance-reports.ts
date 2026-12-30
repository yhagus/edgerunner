import type { APIRequestContext } from '@playwright/test'
import { createProject } from './projects'
import { expect } from './test'

async function postJson(api: APIRequestContext, url: string, data: unknown) {
  const response = await api.post(url, { data })
  expect(response.ok(), await response.text()).toBe(true)
  return response.json()
}

/** A confirmed review whose only requirement was delivered and confirmed as met. */
export async function createVerifiedReview(
  api: APIRequestContext,
  { files = [] }: { files?: { name: string; data: string }[] } = {},
) {
  const project = await createProject(api)
  const base = `/api/v1/projects/${project.id}`
  const area = await postJson(api, `${base}/business-areas`, { name: 'Finance' })
  const requirement = await postJson(api, `${base}/business-requirements`, {
    businessAreaId: area.id,
    reference: 'FIN-1',
    title: 'Issue invoices',
    priority: 'essential',
    criteria: [{ text: 'The customer receives the invoice', mandatory: true }],
  })
  const { id, draftVersion } = await postJson(api, `${base}/acceptance-reviews`, {
    name: 'Spring release',
    deliveryOrder: 1,
    requirementIds: [requirement.id],
  })
  const review = `${base}/acceptance-reviews/${id}`
  const confirmed = await postJson(api, `${review}/confirm`, { draftVersion })
  const criterionId = confirmed.scope.requirements[0].criteria[0].id
  const requirementId = confirmed.scope.requirements[0].requirementId
  await postJson(api, `${review}/delivery-updates`, {
    requirementId,
    status: 'delivered',
    representative: 'Dana Ruiz',
    reportedOn: '2026-01-05',
  })
  const attempt = await postJson(api, `${review}/verification-attempts`, {
    agreementRevision: 1,
    requirementId,
    criterionId,
    result: 'met',
    observer: 'Sam Lee',
    observedOn: '2026-01-06',
    observation: 'The invoice arrived',
    files,
  })
  await postJson(api, `${review}/verification-attempts/confirm`, {
    agreementRevision: 1,
    attemptIds: [attempt.id],
  })
  return { project, reviewId: id as string, attemptId: attempt.id as string }
}
