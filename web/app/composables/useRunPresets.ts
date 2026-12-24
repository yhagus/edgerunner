import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Reads, changes and launches the Run Presets of the open Project. */
export function useRunPresets() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/run-presets'

  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    listPresets: () => unwrap(api.GET(base, { params: { path: { projectId } } })),
    readPreset: (id: string) => unwrap(api.GET(`${base}/{id}`, { params: { path: pathOf(id) } })),
    createPreset: (body: Schemas['RunPresetServiceCreateRunPresetBody']) =>
      unwrap(api.POST(base, { params: { path: { projectId } }, body })),
    updatePreset: (id: string, body: Schemas['RunPresetServiceUpdateRunPresetBody']) =>
      unwrap(api.PATCH(`${base}/{id}`, { params: { path: pathOf(id) }, body })),
    deletePreset: (id: string) => api.DELETE(`${base}/{id}`, { params: { path: pathOf(id) } }),
    /** Launches it in its own mode, or in `mode` for this run only. */
    launchPreset: (id: string, mode?: LaunchMode) =>
      unwrap(
        api.POST(`${base}/{id}/launch`, {
          params: { path: pathOf(id) },
          body: { ...(mode && { mode }) },
        }),
      ),
  }
}
