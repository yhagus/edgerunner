import { describe, expect, it, vi } from 'vitest'
import { ApiError, unreachable } from '~/api/api-error'
import { keepLastAnswer } from '~/utils/keep-last-answer'

const forbidden = new ApiError({ statusCode: 403, errorCode: 'AUTH_FORBIDDEN', message: 'No' })

describe('keepLastAnswer', () => {
  it('bridges a short outage with the answer to the same question', async () => {
    const load = vi.fn().mockResolvedValueOnce('runs of page 1').mockRejectedValue(unreachable())
    const ask = keepLastAnswer(load)

    await ask({ page: 1 })

    await expect(ask({ page: 1 })).resolves.toBe('runs of page 1')
    await expect(ask({ page: 2 })).rejects.toThrow('No answer from the server')
  })

  it('passes on an outage before the first answer, also without a question', async () => {
    const ask = keepLastAnswer(vi.fn().mockRejectedValue(unreachable()))

    await expect(ask(undefined)).rejects.toThrow('No answer from the server')
  })

  it('passes on a refusal', async () => {
    const ask = keepLastAnswer(vi.fn().mockResolvedValueOnce('a run').mockRejectedValue(forbidden))

    await ask('run')

    await expect(ask('run')).rejects.toBe(forbidden)
  })

  it('forgets the answer after a refusal, so that an outage does not bring it back', async () => {
    const load = vi
      .fn()
      .mockResolvedValueOnce('a run')
      .mockRejectedValueOnce(forbidden)
      .mockRejectedValue(unreachable())
    const ask = keepLastAnswer(load)

    await ask('run')
    await expect(ask('run')).rejects.toBe(forbidden)

    await expect(ask('run')).rejects.toThrow('No answer from the server')
  })
})
