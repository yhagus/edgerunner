<script setup lang="ts">
/** Switches between the files and their history. */
const props = defineProps<{ view: QaAssetView }>()

const { linkTo } = useQaAssets()
const { can } = usePermissions()

const isHistory = computed(() => props.view.view === 'commits' || props.view.view === 'commit')

const tabs = computed(() => [
  {
    label: 'Files',
    icon: 'i-lucide-files',
    to: linkTo({ path: props.view.path }),
    isCurrent: !isHistory.value,
  },
  {
    label: 'History',
    icon: 'i-lucide-history',
    to: linkTo({ view: 'commits' }),
    isCurrent: isHistory.value,
  },
])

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
    <nav aria-label="Views of the QA Assets" class="flex gap-1">
      <UButton
        v-for="{ label, icon, to, isCurrent } in tabs"
        :key="label"
        :label="label"
        :icon="icon"
        :to="to"
        :active="isCurrent"
        :aria-current="isCurrent ? 'page' : undefined"
        color="neutral"
        variant="ghost"
        active-variant="soft"
      />
    </nav>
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
