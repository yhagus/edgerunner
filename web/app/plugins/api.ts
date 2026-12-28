import { createAccessTokens } from '~/api/access-tokens'
import { createApiClient, unwrap } from '~/api/api-client'
import { ApiError } from '~/api/api-error'

const channelName = 'edgerunner'
/** Longer than a refresh takes to answer, short enough to wait for. */
const refreshSettleMilliseconds = 2000

export default defineNuxtPlugin((nuxtApp) => {
  const baseUrl = useRuntimeConfig().public.apiBaseUrl
  const publicApi = createApiClient({ baseUrl })

  const accessTokens = createAccessTokens({
    async requestRefresh() {
      try {
        // keepalive: the browser finishes the request and stores the new
        // cookie even when the page is reloaded meanwhile.
        return await unwrap(publicApi.POST('/api/v1/auth/refresh', { body: {}, keepalive: true }))
      } catch (error) {
        if (error instanceof ApiError && error.status === 401) useSession().handleEnd()
        throw error
      }
    },
    onLoginChanged: () => window.location.reload(),
    storage: window.localStorage,
    channelName,
    settleMilliseconds: refreshSettleMilliseconds,
  })

  const api = createApiClient({
    baseUrl,
    tokens: accessTokens,
    // The refused request reports its own failure.
    onForbidden: () =>
      void useSession()
        .reloadProfile()
        .catch(() => undefined),
    onProjectRefusal: (projectId) => void nuxtApp.callHook('project:refusal', projectId),
  })

  return { provide: { api, publicApi, accessTokens } }
})
