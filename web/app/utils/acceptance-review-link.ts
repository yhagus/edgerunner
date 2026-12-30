export function reviewsLink(projectId: string): string {
  return `/projects/${projectId}/user-acceptance/reviews`
}

export function reviewLink(projectId: string, reviewId: string): string {
  return `${reviewsLink(projectId)}/${reviewId}`
}

export function summaryLink(projectId: string, reviewId: string): string {
  return `${reviewLink(projectId, reviewId)}/summary`
}

export function commitmentsLink(projectId: string): string {
  return `/projects/${projectId}/user-acceptance/commitments`
}

export function overviewLink(projectId: string): string {
  return `/projects/${projectId}/user-acceptance/overview`
}

export function coverageLink(projectId: string, reviewId: string): string {
  return `${reviewLink(projectId, reviewId)}?tab=coverage`
}
