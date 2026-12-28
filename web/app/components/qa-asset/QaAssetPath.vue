<script setup lang="ts">
/** Shows the file or folder at one path. Key it by path. */
const props = defineProps<{ view: Extract<QaAssetView, { view?: 'files' }> }>()
const emit = defineEmits<{ read: [commitSha: string] }>()

const toast = useToast()
const { can } = useProjectPermissions()
const { deleteFile, linkTo, projectId, readPath } = useQaAssets()
const { ref: commit, path = '' } = props.view

const {
  data: content,
  error,
  refresh,
} = useAsyncData(`qa-assets-path-${projectId}-${commit ?? ''}-${path}`, () =>
  readPath({ ref: commit, path }),
)

const commitSha = computed(() => {
  if (!content.value) return undefined
  return content.value.kind === 'file' ? content.value.file.commitSha : content.value.tree.commitSha
})
watch(commitSha, (sha) => sha && emit('read', sha))

/** The file, if the user may change it. Only the latest version can be. */
const ownFile = computed(() => {
  if (commit || !can('qa_assets:update')) return undefined
  return content.value?.kind === 'file' ? content.value.file : undefined
})
const obstacle = computed(() => ownFile.value && editObstacle(ownFile.value))

/** Selecting lines is no step to go back to, so it replaces the address. */
async function selectLines(lines: LineRange | undefined) {
  await navigateTo(linkTo({ ref: commit, path, lines }), { replace: true })
}

const deletionOpen = ref(false)

async function deleteOwnFile() {
  if (!ownFile.value) return
  try {
    await deleteFile({ path, version: ownFile.value.sha })
  } catch (refusal) {
    // Shows what the user is about to delete now, if it still exists.
    void refresh()
    throw refusal
  }
  toast.add({ title: `Deleted ${path}`, color: 'success' })
  // Its folder may be gone too: Git has no empty ones.
  await navigateTo(linkTo({}))
}
</script>

<template>
  <div class="flex flex-wrap items-center gap-2 border-b border-default px-3 py-1.5">
    <PathBreadcrumb
      :path="path"
      :link-to-path="(ancestor) => linkTo({ ref: commit, path: ancestor })"
      class="min-w-32 flex-1"
    />
    <UButton
      v-if="path"
      label="History"
      :aria-label="`History of ${path}`"
      icon="i-lucide-history"
      color="neutral"
      variant="outline"
      :to="linkTo({ view: 'commits', path })"
      :ui="{ label: 'max-sm:sr-only' }"
    />
    <RepositoryExplorerPermalink
      v-if="commitSha"
      :to="linkTo({ ref: commitSha, path, lines: view.lines })"
    />
    <UButton
      v-if="isTestSpec(path) && can('test_runs:create')"
      label="Run"
      :aria-label="`Run ${path}`"
      icon="i-lucide-play"
      color="neutral"
      variant="outline"
      :to="
        newTestRunLink(projectId, {
          mode: isApiTestSpec(path) ? 'api_only' : 'ui_headless',
          files: [path],
        })
      "
      :ui="{ label: 'max-sm:sr-only' }"
    />
    <template v-if="ownFile">
      <UButton
        icon="i-lucide-trash-2"
        color="neutral"
        variant="outline"
        :aria-label="`Delete ${path}`"
        @click="deletionOpen = true"
      />
      <UButton
        v-if="!obstacle"
        label="Edit"
        icon="i-lucide-pencil"
        :to="linkTo({ view: 'edit', path })"
        :ui="{ label: 'max-sm:sr-only' }"
      />
    </template>
  </div>
  <p v-if="obstacle" class="border-b border-default px-3 py-2 text-sm text-muted">{{ obstacle }}</p>

  <QaAssetProblem v-if="error" :error="error" :view="view" @retry="refresh()" />
  <div v-else-if="!content" role="status" aria-label="Loading" class="flex-1 p-3">
    <USkeleton class="h-40 w-full" />
  </div>
  <UEmpty
    v-else-if="content.kind === 'directory' && content.tree.entries.length === 0"
    variant="naked"
    icon="i-lucide-folder-open"
    title="No QA Assets here"
    description="Scenarios, Test Specs and fixtures of this Project appear here."
  />
  <RepositoryExplorerDirectory
    v-else-if="content.kind === 'directory'"
    :tree="content.tree"
    :link-to-path="(entryPath) => linkTo({ ref: commit, path: entryPath })"
  />
  <RepositoryExplorerFile
    v-else
    :file="content.file"
    :lines="view.lines"
    @update:lines="selectLines"
  />

  <ConfirmModal
    v-model:open="deletionOpen"
    :title="`Delete ${path}?`"
    description="The file leaves the latest version. The history keeps it: revert the deletion there to bring it back."
    confirm-label="Delete file"
    :error-messages="qaAssetErrors"
    :action="deleteOwnFile"
  />
</template>
