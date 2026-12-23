import { unwrap } from '~/api/api-client'

/** The roles that accounts can have. Stays empty without `roles:read`. */
export function useRoles() {
  const api = useApi()
  const { can } = usePermissions()
  return useAsyncData('roles', () => unwrap(api.GET('/api/v1/roles')), {
    default: () => [],
    immediate: can('roles:read'),
  })
}
