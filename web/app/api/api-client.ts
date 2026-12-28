import createClient from 'openapi-fetch'
import type { Client } from 'openapi-fetch'
import type { AccessTokens } from './access-tokens'
import { failureOf, unreachable } from './api-error'
import type { components, paths } from './schema.gen'

/** The API's messages by name, such as `Schemas['UserView']`. */
export type Schemas = components['schemas']
/** Every call rejects with an ApiError when it fails. */
export type ApiClient = Client<paths>

export interface ApiClientOptions {
  baseUrl: string
  fetch?: (request: Request) => Promise<Response>
  /** Authenticates every request. Leave out for a signed-out client. */
  tokens?: Pick<AccessTokens, 'current' | 'replace'>
  /** Runs when the user lacks a permission, so their profile may be outdated. */
  onForbidden?: () => void
  /**
   * Runs when a request about something inside a Project got 403 or 404: the
   * user may have lost their access to the Project.
   */
  onProjectRefusal?: (projectId: string) => void
}

/** Matches everything below a Project, but not the Project itself. */
const insideProject = /\/api\/v1\/projects\/([^/?]+)\/./

export function createApiClient(options: ApiClientOptions): ApiClient {
  const { tokens, onForbidden, onProjectRefusal } = options
  const sendRequest = options.fetch ?? ((request: Request) => fetch(request))

  async function send(request: Request, token?: string): Promise<Response> {
    if (token) request.headers.set('Authorization', `Bearer ${token}`)
    try {
      return await sendRequest(request)
    } catch (error) {
      if (request.signal.aborted) throw error
      throw unreachable()
    }
  }

  async function sendAuthenticated(
    request: Request,
    { current, replace }: Pick<AccessTokens, 'current' | 'replace'>,
  ): Promise<Response> {
    // Sending a request uses up its body, so the first attempt gets a copy.
    const firstAttempt = request.clone()
    const token = await current()
    const response = await send(firstAttempt, token)
    if (response.status !== 401) return response
    return send(request, await replace(token))
  }

  return createClient<paths>({
    baseUrl: options.baseUrl,
    // Lets the browser store and send the refresh cookie when the API has
    // another origin than the dashboard.
    credentials: 'include',
    async fetch(request) {
      const response = await (tokens ? sendAuthenticated(request, tokens) : send(request))
      if (response.ok) return response
      if (response.status === 403) onForbidden?.()
      if (response.status === 403 || response.status === 404) {
        const projectId = insideProject.exec(request.url)?.[1]
        if (projectId) onProjectRefusal?.(projectId)
      }
      throw await failureOf(response)
    },
  })
}

/** Returns the body of an answer: `await unwrap(api.GET('/api/v1/roles'))`. */
export async function unwrap<Data>(call: Promise<{ data?: Data }>): Promise<Data> {
  const { data } = await call
  if (data === undefined) throw new TypeError('The answer has no body')
  return data
}
