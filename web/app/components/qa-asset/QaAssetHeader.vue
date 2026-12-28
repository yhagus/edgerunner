<script setup lang="ts">
/** Leads to the other views of the QA Assets and to a new file. */
const props = defineProps<{ view: QaAssetView }>()

const { linkTo } = useQaAssets()
const { can } = useProjectPermissions()

const isHistory = computed(() => props.view.view === 'commits' || props.view.view === 'commit')

/** Where a new file most likely belongs. Its form lets the user change it. */
const currentFolder = computed(() => {
  const { path = '' } = props.view
  const name = path.slice(path.lastIndexOf('/') + 1)
  const isFile = props.view.view === 'edit' || name.includes('.')
  return (isFile ? path.slice(0, -name.length - 1) : path) || undefined
})

/** The commit whose files are shown instead of the latest ones. */
const pastCommit = computed(() => ('ref' in props.view ? props.view.ref : undefined))
</script>

<template>
  <div class="flex flex-wrap items-center gap-2">
    <QaAssetTabs :current="isHistory ? 'history' : 'files'" :path="view.path" />
    <UButton
      v-if="can('qa_assets:update')"
      label="New file"
      icon="i-lucide-plus"
      :to="linkTo({ view: 'new', path: currentFolder })"
      class="ms-auto"
    />
  </div>
  <div
    v-if="pastCommit && !isHistory"
    class="flex flex-wrap items-center justify-between gap-2 rounded-md bg-warning/10 px-3 py-2 text-sm"
  >
    <p>These are the QA Assets as they were at commit <code>{{ shortSha(pastCommit) }}</code>.</p>
    <UButton
      label="Open the latest version"
      color="neutral"
      variant="outline"
      :to="linkTo({ path: view.path })"
    />
  </div>
</template>
