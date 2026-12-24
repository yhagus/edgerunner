/**
 * Makes a task run once at a time. Calls during a run share a single further
 * run after it, so that the last one always sees the latest state.
 */
export function coalesce(task: () => Promise<void>): () => Promise<void> {
  let current: Promise<void> | undefined
  let runAgain = false

  async function run() {
    do {
      runAgain = false
      await task()
    } while (runAgain)
  }

  return () => {
    if (current) runAgain = true
    else current = run().finally(() => (current = undefined))
    return current
  }
}
