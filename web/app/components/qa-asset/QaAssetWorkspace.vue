<script setup lang="ts">
/** The tree beside the open file, folder or editor. */
const props = defineProps<{ root: GitTree; view: QaAssetFilesView }>()
const emit = defineEmits<{
  /** What was opened is from another commit than the tree. */
  outdated: []
}>()

const { linkTo, readTree } = useQaAssets()
const { can, askOwner } = useProjectPermissions()
const project = useProject()
const mayEdit = can('qa_assets:update')
/** Why the user may not add a file. An administrator outside the Project has the role, but no part in it. */
const refusal = computed(() =>
  project.value.access.relationship === 'administrator'
    ? {
        title: 'Only members of this Project can add QA Assets',
        description: askOwner('share it with you'),
      }
    : {
        title: 'Your role does not allow adding QA Assets',
        description: 'An administrator can give you a role that does.',
      },
)

const { nodes, expanded, reveal } = useRepositoryTree(
  () => props.root,
  (path) => readTree({ ref: props.root.commitSha, path }),
)
watch(
  () => props.view.path,
  (path) => path && reveal(path),
  { immediate: true },
)

const commit = computed(() => ('ref' in props.view ? props.view.ref : undefined))

async function openPath(path: string) {
  await navigateTo(linkTo({ ref: commit.value, path }))
}

function handleRead(commitSha: string) {
  if (commitSha !== props.root.commitSha) emit('outdated')
}

/** Who may not edit sees the file instead. */
const readView = computed(() =>
  props.view.view === 'edit' ? { path: props.view.path } : props.view,
)
</script>

<template>
  <div class="flex min-h-96 flex-1 gap-4">
    <FileTree
      v-if="root.entries.length > 0"
      v-model:expanded="expanded"
      label="Files"
      :nodes="nodes"
      :selected-path="view.path"
      class="w-64 flex-none rounded-md border border-default p-1 max-lg:hidden xl:w-80"
      @select="({ path }) => openPath(path)"
    />
    <section
      class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-md border border-default"
    >
      <QaAssetNew v-if="view.view === 'new' && mayEdit" :folder="view.path" />
      <UEmpty
        v-else-if="view.view === 'new'"
        role="alert"
        variant="naked"
        icon="i-lucide-lock"
        v-bind="refusal"
      />
      <QaAssetEdit
        v-else-if="view.view === 'edit' && mayEdit"
        :key="`edit ${view.path}`"
        :path="view.path"
      />
      <QaAssetPath
        v-else-if="readView.view !== 'new'"
        :key="view.path"
        :view="readView"
        @read="handleRead"
      />
    </section>
  </div>
</template>
