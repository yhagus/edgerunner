<script setup lang="ts">
/** Loads the latest version of a file into the editor. Key it by path. */
const props = defineProps<{ path: string }>()

const { linkTo, projectId, readFile } = useQaAssets()

const {
  data: file,
  error,
  refresh,
} = useAsyncData(`qa-assets-edit-${projectId}-${props.path}`, () => readFile({ path: props.path }))

const obstacle = computed(() => file.value && editObstacle(file.value))
</script>

<template>
  <QaAssetProblem v-if="error" :error="error" :view="{ path }" @retry="refresh()" />
  <div v-else-if="!file" role="status" aria-label="Loading the editor" class="flex-1 p-3">
    <USkeleton class="h-40 w-full" />
  </div>
  <UEmpty
    v-else-if="obstacle"
    role="alert"
    variant="naked"
    icon="i-lucide-pencil-off"
    :title="obstacle"
    :actions="[
      { label: 'Show the file', color: 'neutral', variant: 'outline', to: linkTo({ path }) },
    ]"
  />
  <QaAssetEditor v-else :file="file" />
</template>
