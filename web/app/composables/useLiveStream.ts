import type { LiveStream, LiveStreamOptions, LiveStreamStatus } from '~/utils/live-stream'

interface LiveStreamSetup extends Pick<
  LiveStreamOptions,
  'eventTypes' | 'finalEventTypes' | 'onEvent' | 'onReset'
> {
  /** Calls the `.../event-links` route of what the user watches. */
  createLink: () => Promise<{ url: string }>
}

/**
 * Follows the live events of a Chat Thread, Test Run or the like, until the
 * component is gone. Call `start` once what the user watches is loaded: the
 * stream begins with events of the past, which are applied to it.
 */
export function useLiveStream({ createLink, ...options }: LiveStreamSetup) {
  const { apiBaseUrl } = useRuntimeConfig().public
  const status = ref<LiveStreamStatus>('connecting')
  let stream: LiveStream | undefined
  let isGone = false

  function start() {
    if (stream || isGone) return
    stream = openLiveStream({
      ...options,
      createUrl: async () => `${apiBaseUrl}${(await createLink()).url}`,
      onStatus: (newStatus) => (status.value = newStatus),
    })
  }

  onScopeDispose(() => {
    isGone = true
    stream?.close()
  })

  return { status: readonly(status), start }
}
