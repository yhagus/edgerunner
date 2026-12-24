import { once } from 'node:events'
import { createServer } from 'node:http'
import type { IncomingHttpHeaders } from 'node:http'
import { text } from 'node:stream/consumers'

export interface WebhookMessage {
  /** Path and query of the request. */
  url: string
  headers: IncomingHttpHeaders
  body: string
}

export interface WebhookReceiver {
  /** Its address, without a path. */
  origin: string
  messages: WebhookMessage[]
  close: () => void
}

/** A service that records the webhook messages it gets, and answers with `status`. */
export async function startWebhookReceiver(status = 200): Promise<WebhookReceiver> {
  const messages: WebhookMessage[] = []
  const server = createServer(async (request, response) => {
    messages.push({
      url: request.url ?? '',
      headers: request.headers,
      body: await text(request),
    })
    response.writeHead(status).end()
  })
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  const address = server.address()
  if (typeof address !== 'object' || !address) throw new Error('the webhook receiver has no port')
  return {
    origin: `http://127.0.0.1:${address.port}`,
    messages,
    close: () => {
      server.closeAllConnections()
      server.close()
    },
  }
}
