import type { ApiClient } from '~/api/api-client'

/**
 * The typed API client, signed in as the current user. Calls reject with an
 * ApiError:
 *
 *     const roles = await unwrap(api.GET('/api/v1/roles'))
 *     await api.DELETE('/api/v1/users/{id}', { params: { path: { id } } })
 */
export function useApi(): ApiClient {
  return useNuxtApp().$api
}
