import { useNow } from '@vueuse/core'
import { unwrap } from '~/api/api-client'

/**
 * A signed URL of a Test Artifact, for elements that cannot send an
 * Authorization header. It works for some minutes only, so whoever shows it
 * calls `renew` when it is needed again.
 */
export function useArtifactLink(artifactId: string) {
  const createLink = useArtifactLinks()
  const now = useNow({ interval: 5_000 })

  const { data, error, refresh } = useAsyncData(`test-artifact-link-${useId()}`, () =>
    createLink(artifactId),
  )
  return {
    url: computed(() => data.value?.url),
    isExpired: computed(() => data.value !== undefined && data.value.expiresAt <= now.value),
    error,
    renew: refresh,
  }
}

/** Creates signed URLs of Test Artifacts. */
export function useArtifactLinks() {
  const api = useApi()
  const { apiBaseUrl } = useRuntimeConfig().public
  return async (artifactId: string): Promise<{ url: string; expiresAt: Date }> => {
    const { url, expiresAt } = await unwrap(
      api.POST('/api/v1/artifacts/{id}/links', { params: { path: { id: artifactId } }, body: {} }),
    )
    return { url: `${apiBaseUrl}${url}`, expiresAt: new Date(expiresAt) }
  }
}
