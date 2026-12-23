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

const { nodes, expanded, reveal } = useRepositoryTree(props.root, (path) =>
  readTree({ ref: commitSha, path }),
)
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
  <div class="flex min-h-96 flex-1 gap-4">
    <FileTree
      v-model:expanded="expanded"
      label="Files"
      :nodes="nodes"
      :selected-path="view.path"
      class="w-64 flex-none rounded-md border border-default p-1 max-lg:hidden xl:w-80"
      @select="({ path }) => openPath(path)"
    />
    <RepositoryExplorerPath
      :key="view.path"
      :repository-id="repositoryId"
      :root="root"
      :view="view"
    />
  </div>
</template>
