import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

export interface RequirementFilter {
  businessAreaId?: string
  priority?: string
  /** A part of the Requirement Reference or title. */
  search?: string
}

/** Reads and changes the requirement library of the open Project. */
export function useBusinessRequirements() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/business-requirements'
  const areas = '/api/v1/projects/{projectId}/business-areas'
  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    listAreas: () => unwrap(api.GET(areas, { params: { path: { projectId } } })),
    createArea: (name: string) =>
      unwrap(api.POST(areas, { params: { path: { projectId } }, body: { name } })),
    renameArea: (id: string, name: string) =>
      unwrap(api.PATCH(`${areas}/{id}`, { params: { path: pathOf(id) }, body: { name } })),
    listRequirements: (query: RequirementFilter & { page: number; limit: number }) =>
      unwrap(api.GET(base, { params: { path: { projectId }, query } })),
    readRequirement: (id: string) =>
      unwrap(api.GET(`${base}/{id}`, { params: { path: pathOf(id) } })),
    createRequirement: (body: Schemas['BusinessRequirementServiceCreateBusinessRequirementBody']) =>
      unwrap(api.POST(base, { params: { path: { projectId } }, body })),
    updateRequirement: (
      id: string,
      body: Schemas['BusinessRequirementServiceUpdateBusinessRequirementBody'],
    ) => unwrap(api.PATCH(`${base}/{id}`, { params: { path: pathOf(id) }, body })),
  }
}
