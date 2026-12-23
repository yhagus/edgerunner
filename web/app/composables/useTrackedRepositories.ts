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
  const key = `tracked-repositories-${projectId}`
  const { data: lastAnswer } = useNuxtData<TrackedRepository[]>(key)
  const syncing = computed(() => lastAnswer.value?.some(isSyncing) ?? false)

  async function load(): Promise<TrackedRepository[]> {
    const params = { path: { projectId } }
    try {
      return await unwrap(api.GET('/api/v1/projects/{projectId}/tracked-repositories', { params }))
    } catch (error) {
      // A sync can take minutes: one lost answer must not take the list away.
      if (syncing.value && lastAnswer.value && isTemporary(error)) return lastAnswer.value
      throw error
    }
  }

  const { data, error, refresh } = useAsyncData(key, load)

  const { pause, resume } = useTimeoutPoll(refresh, pollIntervalMilliseconds, { immediate: false })
  watch(syncing, (isActive) => (isActive ? resume() : pause()), { immediate: true })

  return { repositories: data, error, refresh }
}
