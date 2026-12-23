import type { FileTreeNode } from '~/components/FileTree.vue'

type Directory = { state: 'loading' } | { state: 'failed' } | { state: 'loaded'; tree: GitTree }

/** `a/b/c.ts` is in `a` and `a/b`. */
function directoriesAbove(path: string): string[] {
  const names = path.split('/').slice(0, -1)
  return names.map((_, index) => names.slice(0, index + 1).join('/'))
}

/**
 * The file tree of one commit, which loads each directory when it opens.
 * `readDirectory` reads that commit, so what is loaded stays correct.
 */
export function useRepositoryTree(
  root: GitTree,
  readDirectory: (path: string) => Promise<GitTree>,
) {
  const directories = shallowReactive(
    new Map<string, Directory>([['', { state: 'loaded', tree: root }]]),
  )
  const expanded = ref<string[]>([])
  const nodes = computed(() => nodesIn(root))

  function nodesIn(tree: GitTree): FileTreeNode[] {
    return tree.entries.map(({ path, name, kind }) =>
      kind === 'directory' ? directoryNode(path, name) : { path, name, kind },
    )
  }

  function directoryNode(path: string, name: string): FileTreeNode {
    const directory = directories.get(path)
    const node = { path, name, kind: 'directory', children: [] }
    if (directory?.state === 'failed') {
      return { ...node, note: 'Could not load. Close and open to try again.' }
    }
    if (directory?.state !== 'loaded') return { ...node, note: 'Loading…' }
    const { tree } = directory
    const note = tree.truncated
      ? `First ${tree.entries.length} of ${tree.totalEntries} entries`
      : undefined
    return { ...node, children: nodesIn(tree), note }
  }

  async function load(path: string) {
    const known = directories.get(path)
    if (known && known.state !== 'failed') return
    directories.set(path, { state: 'loading' })
    try {
      directories.set(path, { state: 'loaded', tree: await readDirectory(path) })
    } catch {
      directories.set(path, { state: 'failed' })
    }
  }

  watch(expanded, (paths, previousPaths) => {
    for (const path of paths) if (!previousPaths.includes(path)) void load(path)
  })

  /** Opens the directories that lead to a path. */
  function reveal(path: string) {
    expanded.value = [...new Set([...expanded.value, ...directoriesAbove(path)])]
  }

  return { nodes, expanded, reveal }
}
