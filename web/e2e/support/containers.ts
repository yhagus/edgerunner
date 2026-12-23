import { execFileSync } from 'node:child_process'
import { setTimeout as sleep } from 'node:timers/promises'
import { run } from './run'

const readyTimeoutMilliseconds = 60_000

export interface Container {
  id: string
  /** Address of the published port on this machine. */
  address: string
}

const started: string[] = []

interface ContainerOptions {
  image: string
  port: number
  /** `docker run` flags, such as environment variables. */
  flags?: string[]
  command?: string[]
  /** Runs inside the container until it succeeds. */
  readyCheck: string[]
}

/** Starts a container on a free port. The docker CLI follows the active context. */
export async function startContainer(options: ContainerOptions): Promise<Container> {
  const { image, port, flags = [], command = [], readyCheck } = options
  const ownFlags = ['--detach', '--rm', '--label', 'qa-web-agent.e2e']
  const publish = ['--publish', `127.0.0.1::${port}`]
  const id = await run('docker', ['run', ...ownFlags, ...publish, ...flags, image, ...command])
  started.push(id)
  const deadline = Date.now() + readyTimeoutMilliseconds
  while (!(await succeeds(['exec', id, ...readyCheck]))) {
    if (Date.now() > deadline) throw new Error(`${image} did not become ready`)
    await sleep(200)
  }
  const [address = ''] = (await run('docker', ['port', id, `${port}/tcp`])).split('\n')
  return { id, address }
}

async function succeeds(dockerArguments: string[]) {
  try {
    await run('docker', dockerArguments)
    return true
  } catch {
    return false
  }
}

/**
 * Removes the containers of this run and no others. Synchronous, so that it
 * also works while the process exits.
 */
export function removeStartedContainers() {
  const ids = started.splice(0)
  if (ids.length > 0) execFileSync('docker', ['rm', '--force', '--volumes', ...ids])
}
