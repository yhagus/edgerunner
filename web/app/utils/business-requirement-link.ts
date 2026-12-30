export function requirementsLink(projectId: string): string {
  return `/projects/${projectId}/user-acceptance/requirements`
}

export function requirementLink(projectId: string, requirementId: string): string {
  return `${requirementsLink(projectId)}/${requirementId}`
}

/** Links to the form of a new Business Requirement, in a Business Area if one is chosen. */
export function newRequirementLink(projectId: string, businessAreaId?: string) {
  return {
    path: `${requirementsLink(projectId)}/new`,
    query: businessAreaId ? { area: businessAreaId } : {},
  }
}
