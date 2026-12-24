import type { FileTreeNode } from '~/components/FileTree.vue'

type Directory = { state: 'loading' } | { state: 'failed' } | { state: 'loaded'; tree: GitTree }

/** `a/b/c.ts` is in `a` and `a/b`. */
function directoriesAbove(path: string): string[] {
  const names = path.split('/').slice(0, -1)
  return names.map((_, index) => names.slice(0, index + 1).join('/'))
}

/**
 * The file tree of one commit, which loads each directory when it opens.
 * `readDirectory` reads that commit, so what is loaded stays correct. When
 * `root` becomes that of another commit, the open directories load again.
 */
export function useRepositoryTree(
  root: MaybeRefOrGetter<GitTree>,
  readDirectory: (path: string) => Promise<GitTree>,
) {
  const directories = shallowReactive(new Map<string, Directory>())
  const expanded = ref<string[]>([])
  const nodes = computed(() => nodesIn(toValue(root)))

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
    await read(path)
  }

  async function read(path: string) {
    const { commitSha } = toValue(root)
    let directory: Directory = { state: 'failed' }
    try {
      directory = { state: 'loaded', tree: await readDirectory(path) }
    } catch {
      // The node of a failed directory says so.
    }
    // Meanwhile the tree may show another commit, which reads it again.
    if (toValue(root).commitSha === commitSha) directories.set(path, directory)
  }

  watch(expanded, (paths, previousPaths) => {
    for (const path of paths) if (!previousPaths.includes(path)) void load(path)
  })

  watch(
    () => toValue(root).commitSha,
    () => {
      for (const path of directories.keys()) {
        // An open directory stays in sight until its new content is there.
        if (expanded.value.includes(path)) void read(path)
        else directories.delete(path)
      }
    },
  )

  /** Opens the directories that lead to a path. */
  function reveal(path: string) {
    expanded.value = [...new Set([...expanded.value, ...directoriesAbove(path)])]
  }

  return { nodes, expanded, reveal }
}
