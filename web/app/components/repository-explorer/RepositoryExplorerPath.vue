<script setup lang="ts">
/** The file or directory at one path of a commit. Key it by path. */
const props = defineProps<{
  repositoryId: string
  root: GitTree
  isDirectory: boolean
  view: Extract<ExplorerView, { view?: 'files' }>
}>()

const emit = defineEmits<{ directory: [tree: GitTree] }>()
const { linkTo, permalink, readPath, readTree } = useRepositoryExplorer(props.repositoryId)
const { can } = useProjectPermissions()
const projectId = useProject().value.id
const { commitSha } = props.root
const path = props.view.path ?? ''

const {
  data: content,
  error,
  refresh,
} = useAsyncData(
  `explorer-path-${props.repositoryId}-${commitSha}-${path}`,
  async (): Promise<PathContent> => {
    if (!path) return { kind: 'directory', tree: props.root }
    const query = { ref: commitSha, path }
    if (props.isDirectory) return { kind: 'directory', tree: await readTree(query) }
    return readPath(query)
  },
)

watch(
  content,
  (item) => {
    if (item?.kind === 'directory') emit('directory', item.tree)
  },
  { immediate: true },
)

function closeFile() {
  return navigateTo(linkTo({ ref: props.view.ref }), { replace: true })
}

const pane = useTemplateRef('pane')
function onKeydown(event: KeyboardEvent) {
  if (event.key !== 'Escape' || event.defaultPrevented || event.isComposing) return
  // Leave Escape to dialogs, menus and controls outside Explorer.
  const explorer = pane.value?.closest('[data-explorer]')
  const scope = explorer?.closest('[role="dialog"]') ?? explorer
  if (event.target !== document.body && !scope?.contains(event.target as Node)) return
  event.stopPropagation()
  event.preventDefault()
  void closeFile()
}

onMounted(() => document.addEventListener('keydown', onKeydown))
onUnmounted(() => document.removeEventListener('keydown', onKeydown))

/** Selecting lines is no step to go back to, so it replaces the address. */
async function selectLines(lines: LineRange | undefined) {
  await navigateTo(linkTo({ ref: props.view.ref, path, lines }), { replace: true })
}
</script>

<template>
  <section
    ref="pane"
    class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-md border border-default"
  >
    <div class="flex items-center gap-2 border-b border-default px-3 py-1.5">
      <PathBreadcrumb
        :path="path"
        :link-to-path="(ancestor) => linkTo({ ref: view.ref, path: ancestor })"
        class="min-w-0 flex-1"
      />
      <UButton
        v-if="view.lines && content?.kind === 'file' && can('qa_findings:create')"
        label="New QA Finding"
        icon="i-lucide-bug"
        color="neutral"
        variant="outline"
        :to="
          newQaFindingLink(projectId, {
            code: { repositoryId, commit: commitSha, ref: view.ref, path, lines: view.lines },
          })
        "
        :ui="{ label: '@max-3xl/explorer:sr-only' }"
      />
      <UButton
        v-if="path"
        label="History"
        icon="i-lucide-history"
        color="neutral"
        variant="outline"
        :to="linkTo({ view: 'commits', ref: view.ref, path })"
        :ui="{ label: '@max-3xl/explorer:sr-only' }"
      />
      <RepositoryExplorerPermalink :to="permalink({ ref: commitSha, path, lines: view.lines })" />
      <UButton
        icon="i-lucide-x"
        color="neutral"
        variant="ghost"
        aria-label="Close file"
        aria-keyshortcuts="Escape"
        title="Close file (Esc)"
        @click="closeFile"
      />
    </div>

    <RepositoryExplorerProblem
      v-if="error"
      :error="error"
      :repository-id="repositoryId"
      :view="view"
      @retry="refresh()"
    />
    <div v-else-if="!content" role="status" aria-label="Loading" class="flex-1 p-3">
      <USkeleton class="h-40 w-full" />
    </div>
    <RepositoryExplorerDirectory
      v-else-if="content.kind === 'directory'"
      :tree="content.tree"
      :link-to-path="(entryPath) => linkTo({ ref: view.ref, path: entryPath })"
    />
    <RepositoryExplorerFile
      v-else-if="content.kind === 'file'"
      :file="content.file"
      :lines="view.lines"
      @update:lines="selectLines"
    />
    <UEmpty
      v-else
      variant="naked"
      icon="i-lucide-folder-git-2"
      title="This is a submodule"
      description="Its code is in another repository, which can be read here once it is a Tracked Repository too."
    />
  </section>
</template>
