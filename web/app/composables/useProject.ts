import type { ComputedRef, InjectionKey, Ref } from 'vue'
import type { Schemas } from '~/api/api-client'

type Project = Schemas['ProjectView']

const currentProject: InjectionKey<Ref<Project | undefined>> = Symbol('current Project')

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
  const project = inject(currentProject, undefined)
  return computed(() => {
    if (!project?.value)
      throw new Error('No Project is open here, see pages/projects/[projectId].vue')
    return project.value
  })
}

/** Makes `useProject()` work below `pages/projects/[projectId].vue`. */
export function provideProject(project: Ref<Project | undefined>) {
  provide(currentProject, project)
}
