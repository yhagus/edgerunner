import { isTemporary } from '~/api/api-error'
import type { ChatTakeoverEvent } from '~/utils/chat-event'

/** Whether the page shows the agent's browser, a line that offers to, or nothing. */
export type AgentBrowserView = 'none' | 'hidden' | 'shown'

const retryMilliseconds = 3_000

/**
 * The browser that the agent of a Chat Thread explores with, while it is open.
 * It is a Test Run of its own. Call `refresh` whenever it may have changed, and
 * `handleTakeover` with what the events of the thread tell about control of it.
 */
export function useAgentBrowser(chatThreadId: string) {
  const { can } = useProjectPermissions()
  const { listRuns } = useTestRuns()
  const latest = shallowRef<TestRun>()

  let retryTimer: ReturnType<typeof setTimeout> | undefined
  let isGone = false
  onScopeDispose(() => {
    isGone = true
    clearTimeout(retryTimer)
  })

  // An event says less than the record: a stream begins with browsers of the past.
  const refresh = coalesce(async () => {
    if (!can('test_runs:read')) return
    clearTimeout(retryTimer)
    try {
      const page = { page: 1, limit: 1 }
      const { items } = await listRuns({ chatThreadId, mode: 'exploratory', ...page })
      latest.value = items[0]
    } catch (failure) {
      if (isTemporary(failure) && !isGone) {
        retryTimer = setTimeout(() => void refresh(), retryMilliseconds)
      }
    }
  })

  const browser = computed(() => {
    const run = latest.value
    return run && isActiveTestRun(run) && run.preview !== 'ended' ? run : undefined
  })

  const latestTakeover = shallowRef<ChatTakeoverEvent>()
  /** Undefined while no event has told who has control of this browser. */
  const takeover = computed((): Takeover | undefined =>
    latestTakeover.value?.testRunId === browser.value?.id ? latestTakeover.value : undefined,
  )
  function handleTakeover(event: ChatTakeoverEvent | undefined) {
    latestTakeover.value = event
  }

  return { browser, takeover, refresh, handleTakeover }
}
