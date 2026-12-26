<script setup lang="ts">
/**
 * The files of one commit: the tree beside the open file or directory. Reads
 * by commit SHA, so a sync that moves the branch cannot mix two versions.
 */
const props = defineProps<{
  repositoryId: string
  root: GitTree
  view: Extract<ExplorerView, { view?: 'files' }>
}>()

const { linkTo, readTree } = useRepositoryExplorer(props.repositoryId)
const { commitSha } = props.root

// The tree and the directory listing both tell us which paths are folders.
const folders = new Set<string>()
function rememberFolders(tree: GitTree) {
  for (const entry of tree.entries) {
    if (entry.kind === 'directory') folders.add(entry.path)
  }
}
rememberFolders(props.root)

const { nodes, expanded, reveal } = useRepositoryTree(props.root, async (path) => {
  const tree = await readTree({ ref: commitSha, path })
  rememberFolders(tree)
  return tree
})
watch(
  () => props.view.path,
  (path) => path && reveal(path),
  { immediate: true },
)

async function openPath(path: string) {
  await navigateTo(linkTo({ ref: props.view.ref, path }))
}
</script>

<template>
  <div class="flex min-h-72 flex-1 gap-2 @3xl/explorer:gap-4">
    <FileTree
      v-model:expanded="expanded"
      label="Files"
      :nodes="nodes"
      :selected-path="view.path"
      class="min-w-0 rounded-md border border-default p-1"
      :class="
        view.path
          ? 'w-40 flex-none @max-lg/explorer:hidden @3xl/explorer:w-56 @5xl/explorer:w-72'
          : 'w-full'
      "
      @select="({ path }) => openPath(path)"
    />
    <RepositoryExplorerPath
      v-if="view.path"
      :key="view.path"
      :repository-id="repositoryId"
      :root="root"
      :is-directory="folders.has(view.path)"
      @directory="rememberFolders"
      :view="view"
    />
  </div>
</template>
