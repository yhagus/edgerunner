import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { run } from './run'

/** A real bare Git repository that a Tracked Repository can point at. */
export interface GitRemote {
  /** The `file://` address to register. */
  url: string
  /**
   * Writes files by path on a branch and pushes them, and deletes those that
   * are null. A new branch starts at the latest commit. Returns the commit's
   * full ID.
   */
  commit: (branch: string, files: Record<string, string | Uint8Array | null>) => Promise<string>
  /** Tags the latest commit. */
  tag: (name: string) => Promise<void>
  /** Deletes a branch and the commits that only it has. */
  deleteBranch: (name: string) => Promise<void>
}

/** Keeps the settings of the person who runs the tests out of the commits. */
const gitEnvironment = {
  ...process.env,
  GIT_CONFIG_GLOBAL: '/dev/null',
  GIT_CONFIG_NOSYSTEM: '1',
  GIT_AUTHOR_NAME: 'Dev',
  GIT_AUTHOR_EMAIL: 'dev@e2e.test',
  GIT_COMMITTER_NAME: 'Dev',
  GIT_COMMITTER_EMAIL: 'dev@e2e.test',
}

/** Creates a remote without commits in `directory`. Its default branch is `main`. */
export async function createEmptyGitRemote(directory: string): Promise<GitRemote> {
  const root = await mkdtemp(join(directory, 'remote-'))
  const bare = join(root, 'remote.git')
  const work = join(root, 'work')
  const git = (...args: string[]) => run('git', args, { cwd: root, env: gitEnvironment })
  const inWork = (...args: string[]) => git('-C', work, ...args)
  await git('init', '--quiet', '--bare', '--initial-branch=main', bare)
  await git('init', '--quiet', '--initial-branch=main', work)
  await inWork('remote', 'add', 'origin', bare)

  const branches = new Set<string>()

  async function commit(branch: string, files: Record<string, string | Uint8Array | null>) {
    await inWork('checkout', '--quiet', ...(branches.has(branch) ? [branch] : ['-b', branch]))
    branches.add(branch)
    for (const [path, content] of Object.entries(files)) {
      const file = join(work, path)
      if (content === null) {
        await rm(file)
        continue
      }
      await mkdir(dirname(file), { recursive: true })
      await writeFile(file, content)
    }
    await inWork('add', '--all')
    await inWork('commit', '--quiet', '--message', `Change ${Object.keys(files).join(', ')}`)
    await inWork('push', '--quiet', 'origin', branch)
    return inWork('rev-parse', 'HEAD')
  }

  async function tag(name: string) {
    await inWork('tag', name)
    await inWork('push', '--quiet', 'origin', `refs/tags/${name}`)
  }

  async function deleteBranch(name: string) {
    await git('--git-dir', bare, 'branch', '--delete', '--force', name)
    await git('--git-dir', bare, 'gc', '--quiet', '--prune=now')
  }

  return { url: pathToFileURL(bare).href, commit, tag, deleteBranch }
}

/**
 * Creates a remote of a small web shop in `directory` with three branches: `main`,
 * `staging`, one commit ahead of it, and `feature/login`, one ahead of that.
 */
export async function createGitRemote(directory: string): Promise<GitRemote> {
  const remote = await createEmptyGitRemote(directory)
  await remote.commit('main', {
    'README.md': '# Shop\n',
    'src/cart.ts': 'export const items: string[] = []\n',
  })
  await remote.commit('staging', { 'src/checkout.ts': 'export const total = 0\n' })
  await remote.commit('feature/login', { 'src/login.ts': 'export const signedIn = false\n' })
  return remote
}
