import type RFB from '@novnc/novnc'
import type { LivePreview, LivePreviewStatus } from '~/utils/live-preview'

interface LivePreviewSetup {
  /** Calls the `.../preview-links` route of the Test Run. */
  createLink: () => Promise<{ url: string; viewerId: string }>
  /** The element in which the screen appears, scaled to fit. */
  container: Readonly<Ref<HTMLElement | null>>
  /** Whether keys and the pointer go to the browser. The API decides if they count. */
  isInteractive: () => boolean
  /** Runs for every connection, with the ID that can get control of the browser. */
  onViewer: (viewerId: string) => void
}

/**
 * Shows the browser of a Test Run with noVNC, from `start` until the browser or
 * the component is gone. noVNC is only downloaded then.
 */
export function useLivePreview({
  createLink,
  container,
  isInteractive,
  onViewer,
}: LivePreviewSetup) {
  const { apiBaseUrl } = useRuntimeConfig().public
  const refreshProject = useProjectRefresh()
  const status = ref<LivePreviewStatus>('connecting')
  let NoVnc: typeof RFB | undefined
  let preview: LivePreview | undefined
  let screen: RFB | undefined
  /** A new connection has a new screen, where the user goes on typing. */
  let hadFocus = false

  async function createUrl(): Promise<string> {
    const [link, module] = await Promise.all([createLink(), import('@novnc/novnc')])
    NoVnc = module.default
    onViewer(link.viewerId)
    return webSocketUrl(`${apiBaseUrl}${link.url}`, location.origin)
  }

  function showScreen(socket: WebSocket, onShown: () => void) {
    if (!NoVnc || !container.value) throw new Error('there is nothing to show the screen with')
    const opened = new NoVnc(container.value, socket)
    opened.scaleViewport = true
    opened.background = 'transparent'
    opened.addEventListener('connect', () => {
      onShown()
      if (hadFocus && isInteractive()) focusScreen()
      hadFocus = false
    })
    screen = opened
    applyInteractivity()
    return () => {
      hadFocus = container.value?.contains(document.activeElement) ?? false
      screen = undefined
      opened.disconnect()
    }
  }

  function applyInteractivity() {
    if (!screen) return
    screen.viewOnly = !isInteractive()
    screen.focusOnClick = isInteractive()
  }
  watch(isInteractive, applyInteractivity)

  function focusScreen() {
    screen?.focus({ preventScroll: true })
  }

  /** Presses keys one after the other. They are X11 keysyms, see `keysymsOf`. */
  function pressKeys(keysyms: readonly number[]) {
    for (const keysym of keysyms) screen?.sendKey(keysym, null)
  }

  /** Connects, also after the preview has stopped. */
  function start() {
    stop()
    status.value = 'connecting'
    preview = openLivePreview({
      createUrl,
      showScreen,
      onStatus: (newStatus) => (status.value = newStatus),
    })
  }

  // The connection says so itself, without a request that is refused.
  watch(status, (newStatus) => {
    if (newStatus === 'refused') void refreshProject()
  })

  function stop() {
    preview?.close()
    preview = undefined
  }
  onScopeDispose(stop)

  return { status: readonly(status), start, stop, focusScreen, pressKeys }
}
