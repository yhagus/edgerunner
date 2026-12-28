import { useEventListener } from '@vueuse/core'
import { unwrap } from '~/api/api-client'
import { apiErrorOf, isTemporary } from '~/api/api-error'

const retryMilliseconds = 1_000

/**
 * Who has control of the browser of a live Test Run, and control for this tab.
 * `latest` is what the events of the run told last, or undefined when that is
 * not known. Control ends when the component is gone.
 */
export function useTakeover(runId: string, latest: () => Takeover | undefined) {
  const api = useApi()
  const { profile } = useSession()
  const refreshProject = useProjectRefresh()
  const path = '/api/v1/projects/{projectId}/test-runs/{id}/takeover'
  const params = { path: { projectId: useProject().value.id, id: runId } }

  const takeover = shallowRef<Takeover>()
  const timeLimitAt = ref<string | null>(null)
  /** What this tab claimed last. It counts while the claim is the current one. */
  const claimed = shallowRef<{ takeoverId: string; claimedAt: number }>()
  let viewerId = ''
  let isGone = false
  /** Counts what became known other than from `refresh`. */
  let updates = 0
  /** Somebody else's claim and the user's own look alike until this has an answer. */
  let ownClaim: Promise<void> | undefined

  const holder = computed(() => takeover.value?.holder ?? undefined)
  const isHolder = computed(
    () =>
      claimed.value !== undefined &&
      holder.value !== undefined &&
      claimed.value.claimedAt === Date.parse(holder.value.claimedAt),
  )
  /** The user has control, but from another tab or another device. The API does not tell which. */
  const isHeldElsewhere = computed(
    () =>
      !isHolder.value && holder.value !== undefined && holder.value.user.id === profile.value?.id,
  )
  const endText = computed(
    () => takeover.value?.ended && takeoverEndText(takeover.value.ended, profile.value?.id),
  )

  function learn(current: Takeover) {
    updates += 1
    takeover.value = current
  }

  const refresh = coalesce(async () => {
    const updatesBefore = updates
    try {
      const view = await unwrap(api.GET(path, { params }))
      timeLimitAt.value = view.timeLimitAt
      // What became known meanwhile can be newer than this answer.
      if (updates === updatesBefore) learn(view)
    } catch {
      // The next event tells. Until then nobody seems to have control.
    }
  })

  watch(latest, async (told) => {
    if (!told) return void refresh()
    await ownClaim?.catch(() => undefined)
    if (told !== latest()) return // A newer one waits as well.
    learn(told)
    if (told.ended?.reason === 'access_lost' && told.ended.user.id === profile.value?.id) {
      void refreshProject()
    }
    if (!timeLimitAt.value) void refresh()
  })
  takeover.value = latest()
  void refresh()

  function claim(): Promise<void> {
    ownClaim = requestControl().finally(() => (ownClaim = undefined))
    return ownClaim
  }

  async function requestControl() {
    try {
      const held = await unwrap(api.POST(path, { params, body: { viewerId } }))
      const claimedAt = Date.parse(held.takeover.holder?.claimedAt ?? '')
      claimed.value = { takeoverId: held.takeoverId, claimedAt }
      learn(held.takeover)
      timeLimitAt.value = held.takeover.timeLimitAt
      if (isGone) leave()
    } catch (failure) {
      void refresh()
      throw failure
    }
  }

  async function release() {
    if (!claimed.value) return
    const { takeoverId } = claimed.value
    await api.POST(`${path}/release`, { params, body: { takeoverId } })
    claimed.value = undefined
    // The event says so as well, but maybe later.
    if (holder.value) learn({ holder: null, automation: 'running', ended: null })
    void refresh()
  }

  let retryTimer: ReturnType<typeof setTimeout> | undefined

  /** Call it with the `viewerId` of every new preview: control moves there. */
  async function handleViewer(newViewerId: string) {
    viewerId = newViewerId
    clearTimeout(retryTimer)
    if (!claimed.value) return
    const { takeoverId } = claimed.value
    try {
      await api.PUT(path, { params, body: { takeoverId, viewerId } })
    } catch (failure) {
      if (viewerId !== newViewerId) return
      if (isTemporary(failure)) {
        retryTimer = setTimeout(() => void handleViewer(newViewerId), retryMilliseconds)
      } else if (apiErrorOf(failure)?.code === 'TAKEOVER_LOST') {
        claimed.value = undefined
        void refresh()
      }
    }
  }

  /** Nobody waits for the answer. Without it, control ends soon after the preview closed. */
  function leave() {
    clearTimeout(retryTimer)
    if (!claimed.value) return
    const body = { takeoverId: claimed.value.takeoverId }
    claimed.value = undefined
    api.POST(`${path}/release`, { params, body, keepalive: true }).catch(() => undefined)
  }
  onScopeDispose(() => {
    isGone = true
    leave()
  })
  useEventListener(window, 'pagehide', leave)

  return {
    takeoverId: computed(() => (isHolder.value ? claimed.value?.takeoverId : undefined)),
    holder,
    automation: computed(() => takeover.value?.automation ?? 'none'),
    endText,
    isHolder,
    isHeldElsewhere,
    timeLimitAt: computed(() => timeLimitAt.value),
    refresh,
    claim,
    release,
    handleViewer,
  }
}
