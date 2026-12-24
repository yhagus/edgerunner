import { mkdir, rename, writeFile } from 'node:fs/promises'
import { join } from 'node:path'

/**
 * What a fake runner does in one agent turn or Playwright run, one step after
 * the other. Mirrors Script in internal/runner/fake/script.go, which describes
 * every kind of step.
 */
export interface RunnerScript {
  /** Text in the prompt, or in the arguments of Playwright, that selects this script. */
  match: string
  turn?: Record<string, unknown>[]
  playwright?: Record<string, unknown>[]
}

let scripts = 0

/**
 * Makes the runs that start from now on and contain `script.match` follow the
 * script. Match on text that is unique to the test. `directory` is
 * `stack.runnerDirectory`.
 */
export async function scriptRunner(directory: string, script: RunnerScript) {
  scripts += 1
  await writeInOneStep(join(directory, 'scripts'), String(scripts).padStart(6, '0'), script)
}

/** Lets the scripts go on that wait for `name` with a `waitFor` step. */
export async function signalRunner(directory: string, name: string) {
  await writeInOneStep(join(directory, 'signals'), name, null)
}

/** The server must never read half a file. */
async function writeInOneStep(directory: string, name: string, value: unknown) {
  await mkdir(directory, { recursive: true })
  const path = join(directory, `${name}.json`)
  await writeFile(`${path}.tmp`, JSON.stringify(value))
  await rename(`${path}.tmp`, path)
}
