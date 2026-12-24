import type RFB from '@novnc/novnc'
import type { LivePreview, LivePreviewStatus } from '~/utils/live-preview'

interface LivePreviewSetup {
  /** Calls the `.../preview-links` route of the Test Run. */
  createLink: () => Promise<{ url: string }>
  /** The element in which the screen appears, scaled to fit. */
  container: Readonly<Ref<HTMLElement | null>>
  /** Whether keys and the pointer go to the browser. The API decides if they count. */
  isInteractive: () => boolean
}

/**
 * Shows the browser of a Test Run with noVNC, from `start` until the browser or
 * the component is gone. noVNC is only downloaded then.
 */
export function useLivePreview({ createLink, container, isInteractive }: LivePreviewSetup) {
  const { apiBaseUrl } = useRuntimeConfig().public
  const status = ref<LivePreviewStatus>('connecting')
  let NoVnc: typeof RFB | undefined
  let preview: LivePreview | undefined
  let screen: RFB | undefined

  async function createUrl(): Promise<string> {
    const [link, module] = await Promise.all([createLink(), import('@novnc/novnc')])
    NoVnc = module.default
    return webSocketUrl(`${apiBaseUrl}${link.url}`, location.origin)
  }

  function showScreen(socket: WebSocket, onShown: () => void) {
    if (!NoVnc || !container.value) throw new Error('there is nothing to show the screen with')
    const opened = new NoVnc(container.value, socket)
    opened.scaleViewport = true
    opened.background = 'transparent'
    opened.addEventListener('connect', onShown)
    screen = opened
    applyInteractivity()
    return () => {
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

  function stop() {
    preview?.close()
    preview = undefined
  }
  onScopeDispose(stop)

  return { status: readonly(status), start, stop }
}
