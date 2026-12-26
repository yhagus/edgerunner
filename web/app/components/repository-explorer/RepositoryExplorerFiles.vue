<script setup lang="ts">
/** The files of a ref. Key it by repository and ref. */
const props = defineProps<{
  repositoryId: string
  view: Extract<ExplorerView, { view?: 'files' }>
}>()

const { readTree } = useRepositoryExplorer(props.repositoryId)

const {
  data: root,
  error,
  refresh,
} = useAsyncData(`explorer-root-${props.repositoryId}-${props.view.ref ?? ''}`, () =>
  readTree({ ref: props.view.ref }),
)
</script>

<template>
  <RepositoryExplorerProblem
    v-if="error"
    :error="error"
    :repository-id="repositoryId"
    :view="view"
    @retry="refresh()"
  />
  <div v-else-if="!root" role="status" aria-label="Loading the files" class="flex flex-1 gap-4">
    <USkeleton v-if="view.path" class="w-64 max-lg:hidden" />
    <USkeleton class="min-h-64 flex-1" />
  </div>
  <UEmpty
    v-else-if="root.entries.length === 0"
    variant="outline"
    icon="i-lucide-folder-open"
    title="This commit has no files"
    description="Choose another branch or tag, or look at the commits."
  />
  <RepositoryExplorerSnapshot v-else :repository-id="repositoryId" :root="root" :view="view" />
</template>
