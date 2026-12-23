import { execFile } from 'node:child_process'
import { join } from 'node:path'
import { promisify } from 'node:util'

const execute = promisify(execFile)

export const webDirectory = join(import.meta.dirname, '../..')
/** Holds go.mod, and the configs/ and migrations/ that the commands read. */
export const repositoryRoot = join(webDirectory, '..')

interface RunOptions {
  cwd?: string
  env?: NodeJS.ProcessEnv
}

/** Runs a command and returns its output. Rejects with that output when it fails. */
export async function run(command: string, args: string[], options: RunOptions = {}) {
  try {
    const { stdout } = await execute(command, args, { ...options, maxBuffer: 64 * 1024 * 1024 })
    return stdout.trim()
  } catch (error) {
    const output = error instanceof Error && 'stdout' in error ? String(error.stdout) : ''
    // The message of the original error holds the command and its stderr.
    throw new Error(`${String(error)}\n${output}`, { cause: error })
  }
}
