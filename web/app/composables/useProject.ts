import type { ComputedRef, InjectionKey, Ref } from 'vue'
import type { Schemas } from '~/api/api-client'

type Project = Schemas['ProjectView']

interface OpenProject {
  project: Ref<Project | undefined>
  refresh: () => Promise<void>
}

const openProject: InjectionKey<OpenProject> = Symbol('open Project')

/**
 * The open Project, for every page and component under
 * `pages/projects/[projectId]/`:
 *
 *     const project = useProject()
 *     const path = { projectId: project.value.id }
 *
 * It is loaded before they render, and opening another Project creates them
 * anew, so its `id` never changes during the life of a component.
 */
export function useProject(): ComputedRef<Project> {
  const { project } = injectOpenProject()
  return computed(() => {
    if (!project.value) throw new Error(noProjectMessage)
    return project.value
  })
}

/**
 * Loads the open Project again, after the user changed it or their access to it.
 * Navigation and actions follow at once. A request that the API refuses with 403
 * or 404 inside the Project does this by itself.
 */
export function useProjectRefresh(): () => Promise<void> {
  return injectOpenProject().refresh
}

/** Makes `useProject()` and `useProjectRefresh()` work below `pages/projects/[projectId].vue`. */
export function provideProject(project: Ref<Project | undefined>, refresh: () => Promise<void>) {
  // Once the Project is gone, its pages are about to go too. Until then they
  // keep what they had, so that nothing fails that still looks at it.
  const lastKnown = computed<Project | undefined>((previous) => project.value ?? previous)
  provide(openProject, { project: lastKnown, refresh })
}

const noProjectMessage = 'No Project is open here, see pages/projects/[projectId].vue'

function injectOpenProject(): OpenProject {
  const open = inject(openProject, undefined)
  if (!open) throw new Error(noProjectMessage)
  return open
}
