import type { Permission } from '~/utils/permission'

/**
 * What the current user may do in the open Project. Everything below
 * `pages/projects/[projectId].vue` asks here, because the user's relationship
 * to the Project can take away what their roles grant:
 *
 *     const { can } = useProjectPermissions()
 *     const mayCreate = computed(() => can('test_runs:create'))
 *
 * Where something is missing that they may not set up, `askOwner('add one')`
 * says who can.
 *
 * Ask `usePermissions()` about what belongs to no Project, such as Git credentials.
 */
export function useProjectPermissions() {
  const project = useProject()

  function can(permission: Permission): boolean {
    return hasProjectPermission(project.value, permission)
  }

  function askOwner(task: string): string {
    return askProjectOwner(project.value, task)
  }

  return { can, askOwner }
}
