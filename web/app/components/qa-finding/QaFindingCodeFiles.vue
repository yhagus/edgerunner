<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** The files of one commit, to pick lines of one of them. */
const props = defineProps<{ repositoryId: string; root: GitTree }>()
const emit = defineEmits<{ pick: [path: string, lines: LineRange] }>()

const { readPath, readTree } = useRepositoryExplorer(props.repositoryId)
const { commitSha } = props.root

const { nodes, expanded } = useRepositoryTree(props.root, (path) =>
  readTree({ ref: commitSha, path }),
)

const openPath = ref<string>()
const lines = ref<LineRange>()

const {
  data: content,
  error,
  status,
} = useAsyncData(
  `qa-finding-file-${useId()}`,
  async () => (openPath.value ? await readPath({ ref: commitSha, path: openPath.value }) : null),
  { watch: [openPath] },
)

function handleSelect({ path }: { path: string }) {
  openPath.value = path
  lines.value = undefined
}

const picked = computed(() => {
  if (!openPath.value || !lines.value) return undefined
  return { path: openPath.value, lines: lines.value }
})

function handlePick() {
  if (picked.value) emit('pick', picked.value.path, picked.value.lines)
}
</script>

<template>
  <div class="flex min-h-0 flex-1 gap-3 max-md:flex-col">
    <FileTree
      v-model:expanded="expanded"
      label="Files"
      :nodes="nodes"
      :selected-path="openPath"
      class="rounded-md border border-default p-1 max-md:h-40 max-md:flex-none md:w-64 md:flex-none"
      @select="handleSelect"
    />
    <section
      :aria-label="openPath ?? 'No file is open'"
      class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-md border border-default"
    >
      <UEmpty
        v-if="!openPath"
        variant="naked"
        icon="i-lucide-file-code"
        title="Open a file to pick its lines"
      />
      <UEmpty
        v-else-if="error"
        role="alert"
        variant="naked"
        icon="i-lucide-circle-alert"
        title="The file could not load"
        :description="describeError(error)"
      />
      <USkeleton
        v-else-if="status === 'pending' || !content"
        role="status"
        aria-label="Loading the file"
        class="flex-1"
      />
      <RepositoryExplorerFile
        v-else-if="content.kind === 'file'"
        v-model:lines="lines"
        :file="content.file"
      />
      <UEmpty
        v-else
        variant="naked"
        icon="i-lucide-folder-git-2"
        title="This is not a file"
        description="A submodule has its code in another repository."
      />
    </section>
  </div>
  <div class="flex flex-wrap items-center justify-end gap-3">
    <p role="status" class="min-w-0 text-sm wrap-anywhere text-muted">
      {{
        picked
          ? codeLocation({
              path: picked.path,
              startLine: picked.lines.start,
              endLine: picked.lines.end,
            })
          : 'No lines are chosen yet'
      }}
    </p>
    <UButton label="Add these lines" :disabled="!picked" @click="handlePick" />
  </div>
</template>
