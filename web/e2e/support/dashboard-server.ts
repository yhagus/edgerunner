import { createReadStream } from 'node:fs'
import { stat } from 'node:fs/promises'
import { createServer, request } from 'node:http'
import type { IncomingMessage, ServerResponse } from 'node:http'
import { extname, join, normalize } from 'node:path'
import type { Duplex } from 'node:stream'
import { text } from 'node:stream/consumers'
import { setTimeout as sleep } from 'node:timers/promises'
import { webDirectory } from './run'

const publicDirectory = join(webDirectory, '.output/public')
const contentTypes: Record<string, string> = {
  '.css': 'text/css',
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript',
  '.json': 'application/json',
  '.svg': 'image/svg+xml',
}

export interface DashboardServer {
  url: string
  /** Holds back the API's answers on one path, as a slow network does. */
  delayAnswers: (path: string, milliseconds: number) => void
  /**
   * The bodies that the browser sent to one path so far, to prove that a
   * write-only value arrived as entered. Playwright cannot read them, because
   * the dashboard sends Request objects.
   */
  sentBodies: (method: string, path: string) => string[]
  /**
   * Ends all open event streams and answers the next requests for one with 401,
   * as after a long pause that outlived the signed URL.
   */
  cutEventStreams: (options: { refusals: number }) => void
  /** Breaks all open WebSockets without a goodbye, as a lost network does. */
  cutWebSockets: () => void
  close: () => Promise<void>
}

/**
 * Serves the built dashboard and passes /api on, as a reverse proxy in
 * production does. `apiAddress` is read per request, because the control
 * plane starts later: it has to know the dashboard's URL.
 */
export async function startDashboardServer(apiAddress: () => string): Promise<DashboardServer> {
  const answerDelays = new Map<string, number>()
  const bodies = new Map<string, string[]>()
  const eventStreams = new Set<ServerResponse>()
  const webSockets = new Set<Duplex>()
  let refusalsLeft = 0

  /** Returns whether it answered a request for an event stream itself. */
  function refuseEventStream(outgoing: ServerResponse): boolean {
    if (refusalsLeft > 0) {
      refusalsLeft -= 1
      outgoing.writeHead(401).end()
      return true
    }
    eventStreams.add(outgoing)
    outgoing.on('close', () => eventStreams.delete(outgoing))
    return false
  }

  async function recordBody(incoming: IncomingMessage, pathname: string) {
    const route = `${incoming.method} ${pathname}`
    // Leaving a page can cut a request short.
    const body = await text(incoming).catch(() => '')
    bodies.set(route, [...(bodies.get(route) ?? []), body])
  }

  const server = createServer((incoming, outgoing) => {
    const { pathname } = new URL(incoming.url ?? '/', 'http://localhost')
    if (pathname.startsWith('/api/')) {
      if (pathname.endsWith('/events') && refuseEventStream(outgoing)) return
      forward(incoming, outgoing, apiAddress(), answerDelays.get(pathname))
      void recordBody(incoming, pathname)
    } else void serveFile(pathname, outgoing)
  })
  server.on('upgrade', (incoming, socket, head) => {
    webSockets.add(socket)
    socket.on('close', () => webSockets.delete(socket))
    forwardUpgrade(incoming, socket, head, apiAddress())
  })
  const cutWebSockets = () => webSockets.forEach((socket) => socket.destroy())
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  const address = server.address()
  if (typeof address !== 'object' || !address) throw new Error('the dashboard has no port')
  return {
    url: `http://127.0.0.1:${address.port}`,
    delayAnswers: (path, milliseconds) => void answerDelays.set(path, milliseconds),
    sentBodies: (method, path) => bodies.get(`${method} ${path}`) ?? [],
    cutEventStreams: ({ refusals }) => {
      refusalsLeft = refusals
      for (const stream of eventStreams) stream.destroy()
    },
    cutWebSockets,
    close: () =>
      new Promise((resolve) => {
        server.close(() => resolve())
        server.closeAllConnections()
        cutWebSockets() // The line above leaves them open.
      }),
  }
}

function forward(
  incoming: IncomingMessage,
  outgoing: ServerResponse,
  address: string,
  answerDelay = 0,
) {
  const { method, headers, url } = incoming
  const upstream = request(`http://${address}${url}`, { method, headers }, async (answer) => {
    if (answerDelay > 0) await sleep(answerDelay)
    outgoing.writeHead(answer.statusCode ?? 502, answer.headers)
    answer.pipe(outgoing)
  })
  upstream.on('error', () => {
    if (!outgoing.headersSent) outgoing.writeHead(502)
    outgoing.end()
  })
  // Ends streaming answers when the browser leaves.
  outgoing.on('close', () => upstream.destroy())
  incoming.pipe(upstream)
}

/** Connects a WebSocket of the browser with the API, or passes on why the API refuses it. */
function forwardUpgrade(
  { method, headers, url }: IncomingMessage,
  browser: Duplex,
  head: Buffer,
  address: string,
) {
  const upstream = request(`http://${address}${url}`, { method, headers })
  upstream.on('upgrade', (answer, api, apiHead) => {
    browser.write(headOf(answer))
    browser.write(apiHead)
    api.write(head)
    browser.pipe(api).pipe(browser)
    browser.on('close', () => api.destroy())
    api.on('close', () => browser.destroy())
    api.on('error', () => browser.destroy())
  })
  upstream.on('response', (answer) => {
    browser.write(headOf(answer))
    answer.pipe(browser)
  })
  upstream.on('error', () => browser.destroy())
  browser.on('error', () => upstream.destroy())
  upstream.end()
}

/** The status line and headers of an answer, as they were. */
function headOf({ statusCode, statusMessage, rawHeaders }: IncomingMessage): string {
  const lines = [`HTTP/1.1 ${statusCode} ${statusMessage}`]
  for (let i = 0; i < rawHeaders.length; i += 2)
    lines.push(`${rawHeaders[i]}: ${rawHeaders[i + 1]}`)
  return `${lines.join('\r\n')}\r\n\r\n`
}

async function serveFile(pathname: string, outgoing: ServerResponse) {
  const file = join(publicDirectory, normalize(pathname))
  const isFile = await stat(file).then(
    (entry) => entry.isFile(),
    () => false,
  )
  // Every other path is a route of the single-page app.
  const served = isFile ? file : join(publicDirectory, '200.html')
  outgoing.setHeader('Content-Type', contentTypes[extname(served)] ?? 'application/octet-stream')
  createReadStream(served).pipe(outgoing)
}
