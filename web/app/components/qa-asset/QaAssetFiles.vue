<script setup lang="ts">
/** The files of the latest version, or of the commit in the view. Key it by that commit. */
const props = defineProps<{ view: QaAssetFilesView }>()

const { projectId, readTree } = useQaAssets()
const commit = 'ref' in props.view ? props.view.ref : undefined

const {
  data: root,
  error,
  refresh,
} = useAsyncData(`qa-assets-root-${projectId}-${commit ?? ''}`, () => readTree({ ref: commit }))

/** Follows a change of the files. A refresh would take the open editor away when it fails. */
async function reloadTree() {
  try {
    root.value = await readTree({ ref: commit })
  } catch {
    // The tree stays as it was. Opening another file tries again.
  }
}
</script>

<template>
  <QaAssetProblem v-if="error" :error="error" :view="view" @retry="refresh()" />
  <div v-else-if="!root" role="status" aria-label="Loading the files" class="flex flex-1 gap-4">
    <USkeleton class="w-64 max-lg:hidden" />
    <USkeleton class="min-h-64 flex-1" />
  </div>
  <QaAssetWorkspace v-else :root="root" :view="view" @outdated="reloadTree" />
</template>
