import { describe, expect, it, vi } from 'vitest'
import { createApiClient, unwrap } from '~/api/api-client'
import { ApiError } from '~/api/api-error'

const user = { name: 'Rani', email: 'rani@example.test', password: 'long-enough' }

/** Answers each request with the next handler. */
function serve(...handlers: ((request: Request) => Response | Promise<Response>)[]) {
  const requests: { authorization: string | null; body: string }[] = []
  const fetch = vi.fn(async (request: Request) => {
    const authorization = request.headers.get('Authorization')
    requests.push({ authorization, body: await request.clone().text() })
    const handler = handlers.shift()
    if (!handler) throw new Error('unexpected request')
    return handler(request)
  })
  return { fetch, requests }
}

function failure(status: number, errorCode: string, details?: object[]) {
  return Response.json({ statusCode: status, errorCode, message: 'Refused', details }, { status })
}

const tokens = {
  current: () => Promise.resolve('expired'),
  replace: () => Promise.resolve('renewed'),
}

describe('API client', () => {
  it('repeats a request with its body after replacing a refused token', async () => {
    const { fetch, requests } = serve(
      () => failure(401, 'AUTH_UNAUTHENTICATED'),
      () => Response.json({ id: 'u1' }, { status: 201 }),
    )
    const api = createApiClient({ baseUrl: 'http://api.test', fetch, tokens })

    const created = await unwrap(api.POST('/api/v1/users', { body: user }))

    expect(created.id).toBe('u1')
    expect(requests).toEqual([
      { authorization: 'Bearer expired', body: JSON.stringify(user) },
      { authorization: 'Bearer renewed', body: JSON.stringify(user) },
    ])
  })

  it('rejects with the code and field messages of a refused request', async () => {
    const details = [{ field: 'email', errors: ['must be a valid email address'] }]
    const { fetch } = serve(() => failure(400, 'VALIDATION_FAILED', details))
    const api = createApiClient({ baseUrl: 'http://api.test', fetch, tokens })

    const request = api.POST('/api/v1/users', { body: user })

    await expect(request).rejects.toMatchObject({
      status: 400,
      code: 'VALIDATION_FAILED',
      fields: details,
    })
  })

  it('rejects with an ApiError when the server cannot be reached', async () => {
    const { fetch } = serve(() => Promise.reject(new TypeError('Failed to fetch')))
    const api = createApiClient({ baseUrl: 'http://api.test', fetch, tokens })

    const request = api.GET('/api/v1/roles')

    await expect(request).rejects.toBeInstanceOf(ApiError)
    await expect(request).rejects.toMatchObject({ code: 'UNREACHABLE' })
  })

  it('reports a refused permission', async () => {
    const { fetch } = serve(() => failure(403, 'AUTH_FORBIDDEN'))
    const onForbidden = vi.fn()
    const api = createApiClient({ baseUrl: 'http://api.test', fetch, tokens, onForbidden })

    await expect(api.GET('/api/v1/roles')).rejects.toMatchObject({ status: 403 })

    expect(onForbidden).toHaveBeenCalledOnce()
  })
})
