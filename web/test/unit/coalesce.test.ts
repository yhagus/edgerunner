import { expect, it, vi } from 'vitest'
import { coalesce } from '~/utils/coalesce'

it('runs once more for all calls during a run', async () => {
  const task = vi.fn(() => Promise.resolve())
  const run = coalesce(task)

  await Promise.all([run(), run(), run()])
  expect(task).toHaveBeenCalledTimes(2)

  await run()
  expect(task).toHaveBeenCalledTimes(3)
})

it('runs again after a failure', async () => {
  const task = vi.fn(() => Promise.resolve()).mockRejectedValueOnce(new Error('away'))
  const run = coalesce(task)

  await expect(run()).rejects.toThrow('away')
  await run()
  expect(task).toHaveBeenCalledTimes(2)
})
