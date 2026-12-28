import type { Permission } from '~/utils/permission'

/**
 * What the roles of the current user grant. Inside a Project, use
 * `useProjectPermissions()` instead. Always ask for a permission, never for a
 * role: administrators can change what each role grants.
 *
 *     const { can } = usePermissions()
 *     const mayCreate = computed(() => can('projects:create'))
 */
export function usePermissions() {
  const { profile } = useSession()

  function can(permission: Permission): boolean {
    return profile.value?.permissions.includes(permission) ?? false
  }

  return { can }
}
