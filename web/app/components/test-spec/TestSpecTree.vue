<script setup lang="ts">
/** The latest QA Assets as a tree of folders with a checkbox per Test Spec. */
const props = defineProps<{ folder: string }>()
const selected = defineModel<string[]>({ required: true })

const { projectId, readTree } = useQaAssets()
const {
  data: root,
  error,
  refresh,
} = useAsyncData(`test-specs-root-${projectId}`, () => readTree({}))

/** Opens the folders that lead to the one to look in first, and that one. */
const firstPath = `${props.folder}/`
</script>

<template>
  <RequestError
    v-if="error"
    title="The QA Assets could not load"
    :error="error"
    @retry="refresh()"
  />
  <div v-else-if="!root" role="status" aria-label="Loading the QA Assets">
    <USkeleton class="h-40 w-full" />
  </div>
  <TestSpecFolders v-else v-model="selected" :root="root" :first-path="firstPath" />
</template>
