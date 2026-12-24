/** The parts of a service worker that the guard uses. */
interface GuardedWorker {
  registration: { scope: string }
  addEventListener: (type: 'fetch', listener: (event: GuardedFetchEvent) => void) => void
}
interface GuardedFetchEvent {
  request: Pick<Request, 'url' | 'destination'>
  respondWith: (response: Response) => void
  stopImmediatePropagation: () => void
}

/**
 * Runs in front of the service worker of Playwright's trace viewer, which
 * shares the origin of the dashboard. That worker loads a trace from any
 * address, and answers requests with files from the trace. The guard
 *
 * - refuses traces that the open page did not hand over itself as a Blob, so
 *   that a link cannot show somebody a trace from elsewhere, and
 * - refuses scripts that are not files of the viewer, because those would come
 *   from the trace.
 *
 * copy-trace-viewer.ts copies the source text of this function, so it must not
 * use anything from outside.
 */
export function guardTraceViewer(worker: GuardedWorker) {
  const scriptDestinations = ['script', 'worker', 'sharedworker', 'audioworklet', 'paintworklet']
  const viewerScript = /^(assets\/)?[\w.-]+\.js$/

  worker.addEventListener('fetch', (event) => {
    const { url, destination } = event.request
    const { scope } = worker.registration
    const { origin, pathname, searchParams } = new URL(url)
    const isInScope = url.startsWith(scope)

    const trace = searchParams.get('trace')
    const isForeignTrace = isInScope && trace !== null && !trace.startsWith(`blob:${origin}/`)
    const isForeignScript =
      scriptDestinations.includes(destination) &&
      !(isInScope && viewerScript.test(pathname.slice(new URL(scope).pathname.length)))

    if (!isForeignTrace && !isForeignScript) return
    event.stopImmediatePropagation()
    event.respondWith(new Response('Refused by the dashboard', { status: 403 }))
  })
}
