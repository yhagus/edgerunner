import { useTimeoutPoll } from '@vueuse/core'
import { unwrap } from '~/api/api-client'

/** Slow enough for a whole team behind one address to stay below the API's request limit. */
const pollIntervalMilliseconds = 3_000

/**
 * The Tracked Repositories of a Project. While one of them syncs, the list
 * refreshes itself until every sync has settled or the component is gone.
 */
export function useTrackedRepositories(projectId: string) {
  const api = useApi()
  const listLatest = keepLastAnswer((path: { projectId: string }) =>
    unwrap(api.GET('/api/v1/projects/{projectId}/tracked-repositories', { params: { path } })),
  )

  const { data, error, refresh } = useAsyncData(`tracked-repositories-${projectId}`, () =>
    listLatest({ projectId }),
  )
  const syncing = computed(() => data.value?.some(isSyncing) ?? false)

  const { pause, resume } = useTimeoutPoll(refresh, pollIntervalMilliseconds, { immediate: false })
  watch(syncing, (isActive) => (isActive ? resume() : pause()), { immediate: true })

  return { repositories: data, error, refresh }
}
