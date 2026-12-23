import { once } from 'node:events'
import { createServer } from 'node:net'
import type { Socket } from 'node:net'

export interface StalledHost {
  /** Host and port to connect to. */
  address: string
  /** Hangs up on everyone who waits, and on everyone who still connects. */
  hangUp: () => void
  close: () => Promise<void>
}

/** A host that accepts connections and never says a word, so that a sync stays in progress. */
export async function startStalledHost(): Promise<StalledHost> {
  const waiting = new Set<Socket>()
  let hungUp = false
  const server = createServer((socket) => {
    socket.on('error', () => socket.destroy())
    if (hungUp) socket.destroy()
    else waiting.add(socket)
  })
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  const address = server.address()
  if (typeof address !== 'object' || !address) throw new Error('the stalled host has no port')

  function hangUp() {
    hungUp = true
    for (const socket of waiting) socket.destroy()
  }

  return {
    address: `127.0.0.1:${address.port}`,
    hangUp,
    close: () => {
      hangUp()
      return new Promise((resolve) => server.close(() => resolve()))
    },
  }
}
