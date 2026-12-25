import { mkdir, readFile, readdir, rename, rm, writeFile } from 'node:fs/promises'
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
  /** The browser session that saving a Browser Auth State captures, as `storageState` has it. */
  authState?: Record<string, unknown>
  /** Makes the session that a person left in the browser impossible to read. */
  sessionUnknown?: boolean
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

/**
 * Says what the browser does that the agent opens next with `browser_explore`.
 * Nothing about such a run is unique, so other runs without a tag would follow
 * this script too: call `forgetAgentBrowser` after the test.
 */
export async function scriptAgentBrowser(directory: string, playwright: Record<string, unknown>[]) {
  const script = { match: 'test --retries=0', playwright }
  await writeInOneStep(join(directory, 'scripts'), agentBrowserScript, script)
}

export async function forgetAgentBrowser(directory: string) {
  await rm(join(directory, 'scripts', `${agentBrowserScript}.json`), { force: true })
}

/** Comes after all numbers, so that the script of a tag goes first. */
const agentBrowserScript = 'agent-browser'

/** What reached the screens of fake browsers from a keyboard or pointer. */
export async function screenInputs(directory: string): Promise<string[]> {
  return readdir(join(directory, 'input')).catch(() => [])
}

/** An event of a keyboard or pointer, see Input in internal/runner/fake/script.go. */
interface ScreenInput {
  /** The X11 keysym, which is the character code for Latin text. */
  key?: number
  down?: boolean
  buttons?: number
  x?: number
  y?: number
}

/**
 * Follows what reaches the screens of fake browsers from now on. A worker runs
 * one test at a time, so all of it belongs to the test.
 */
export async function followScreenInput(directory: string) {
  const past = new Set(await screenInputs(directory))

  async function inputs(): Promise<ScreenInput[]> {
    const names = (await screenInputs(directory)).filter((name) => name.endsWith('.json'))
    const files = names.filter((name) => !past.has(name)).toSorted()
    return Promise.all(
      files.map(async (name) => JSON.parse(await readFile(join(directory, 'input', name), 'utf8'))),
    )
  }

  return {
    inputs,
    /** The keysyms that were pressed, in order. */
    async pressedKeys(): Promise<number[]> {
      return (await inputs()).flatMap(({ key, down }) => (key && down ? [key] : []))
    },
    /** The keysyms that are still down. */
    async heldKeys(): Promise<number[]> {
      const held = new Set<number>()
      for (const { key, down } of await inputs()) {
        if (!key) continue
        if (down) held.add(key)
        else held.delete(key)
      }
      return [...held]
    },
  }
}

/** Lets the scripts go on that wait for `name` with a `waitFor` step. */
export async function signalRunner(directory: string, name: string) {
  await writeInOneStep(join(directory, 'signals'), name, null)
}

/** What a fake runner was asked to run, see Request in internal/runner/fake/script.go. */
export interface RunnerRequest {
  args: string[]
  env: Record<string, string>
  stdin: string
  /** Directories of the host by their path in the container. */
  mounts: { source: string; target: string }[]
  /** The content of files that only the runner sees, by name. */
  files: Record<string, string>
}

/** Finds the runs whose prompt or arguments contain `text`, oldest first. */
export async function runnerRequests(directory: string, text: string): Promise<RunnerRequest[]> {
  const folder = join(directory, 'requests')
  const names = (await readdir(folder)).filter((name) => name.endsWith('.json')).toSorted()
  const files = await Promise.all(names.map((name) => readFile(join(folder, name), 'utf8')))
  return files
    .map((file): RunnerRequest => JSON.parse(file))
    .filter(({ args, stdin }) => [...args, stdin].join(' ').includes(text))
}

/** The server must never read half a file. */
async function writeInOneStep(directory: string, name: string, value: unknown) {
  await mkdir(directory, { recursive: true })
  const path = join(directory, `${name}.json`)
  await writeFile(`${path}.tmp`, JSON.stringify(value))
  await rename(`${path}.tmp`, path)
}
