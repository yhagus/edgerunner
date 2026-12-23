import { useTimeoutPoll } from '@vueuse/core'
import { unwrap } from '~/api/api-client'
import { isTemporary } from '~/api/api-error'

/** Slow enough for a whole team behind one address to stay below the API's request limit. */
const pollIntervalMilliseconds = 3_000

/**
 * The Tracked Repositories of a Project. While one of them syncs, the list
 * refreshes itself until every sync has settled or the component is gone.
 */
export function useTrackedRepositories(projectId: string) {
  const api = useApi()
  let lastAnswer: TrackedRepository[] | undefined

  async function load(): Promise<TrackedRepository[]> {
    const params = { path: { projectId } }
    try {
      lastAnswer = await unwrap(
        api.GET('/api/v1/projects/{projectId}/tracked-repositories', { params }),
      )
    } catch (error) {
      // A sync can take minutes: one lost answer must not take the list away.
      if (!lastAnswer?.some(isSyncing) || !isTemporary(error)) throw error
    }
    return lastAnswer
  }

  const { data, error, refresh } = useAsyncData(`tracked-repositories-${projectId}`, load)
  const syncing = computed(() => data.value?.some(isSyncing) ?? false)

  const { pause, resume } = useTimeoutPoll(refresh, pollIntervalMilliseconds, { immediate: false })
  watch(syncing, (isActive) => (isActive ? resume() : pause()), { immediate: true })

  return { repositories: data, error, refresh }
}
