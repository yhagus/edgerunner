import { unwrap } from '~/api/api-client'

/** What signed-out visitors may do, such as creating their own account. */
export function useAuthSettings() {
  const { $publicApi } = useNuxtApp()
  return useAsyncData('auth-settings', () => unwrap($publicApi.GET('/api/v1/auth/settings')))
}
