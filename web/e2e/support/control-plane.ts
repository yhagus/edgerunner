import { spawn } from 'node:child_process'
import { join } from 'node:path'
import { repositoryRoot } from './run'

const startTimeoutMilliseconds = 30_000
const listening = /\[HTTP\] server listening".*?"?addr"?[=:]"?([^\s",]+)/

/** Settings of the Go server by environment variable. */
export type Settings = Record<string, string>

export interface ControlPlane {
  /** Host and port of the HTTP API. */
  address: string
  logs: () => string
  stop: () => Promise<void>
}

/** Returns the environment of a command: its settings and nothing personal. */
export function commandEnvironment(settings: Settings): NodeJS.ProcessEnv {
  const { PATH, HOME, TMPDIR } = process.env
  return { PATH, HOME, TMPDIR, ...settings }
}

/** Runs the compiled server on a free port and waits until it listens. */
export async function startControlPlane(
  binaryDirectory: string,
  settings: Settings,
): Promise<ControlPlane> {
  const server = spawn(join(binaryDirectory, 'server'), {
    cwd: repositoryRoot,
    env: commandEnvironment(settings),
  })
  const exited = new Promise<void>((resolve) => server.once('exit', () => resolve()))
  let output = ''

  const address = await new Promise<string>((resolve, reject) => {
    const fail = (reason: string) => {
      server.kill()
      reject(new Error(`the server ${reason}\n${output}`))
    }
    const timer = setTimeout(() => fail('did not start in time'), startTimeoutMilliseconds)
    server.once('error', (error) => fail(`could not run: ${error.message}`))
    server.once('exit', () => fail('stopped'))
    const read = (chunk: Buffer) => {
      output += chunk.toString()
      const match = listening.exec(output)
      if (!match?.[1]) return
      clearTimeout(timer)
      resolve(match[1])
    }
    server.stdout.on('data', read)
    server.stderr.on('data', read)
  })

  return {
    address,
    logs: () => output,
    async stop() {
      server.kill('SIGTERM')
      await exited
    },
  }
}
