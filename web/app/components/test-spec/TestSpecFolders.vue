<script setup lang="ts">
/** Holds which folders are open, and loads each one when it opens. */
const props = defineProps<{
  root: GitTree
  /** The folders above this path are open at first. */
  firstPath: string
  /** Tags by the path of their Test Spec. */
  tags: ReadonlyMap<string, string[]>
}>()
const selected = defineModel<string[]>({ required: true })

const { readTree } = useQaAssets()
const { nodes, expanded, reveal } = useRepositoryTree(
  () => props.root,
  (path) => readTree({ ref: props.root.commitSha, path }),
)
for (const path of [props.firstPath, ...selected.value]) reveal(path)
</script>

<template>
  <TestSpecFolder v-model="selected" v-model:expanded="expanded" :nodes="nodes" :tags="tags" />
</template>
