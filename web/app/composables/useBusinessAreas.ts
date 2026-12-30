/** The Business Areas of the open Project, by name. */
export function useBusinessAreas() {
  const { listAreas, projectId } = useBusinessRequirements()
  return useAsyncData(`business-areas-${projectId}`, listAreas)
}
