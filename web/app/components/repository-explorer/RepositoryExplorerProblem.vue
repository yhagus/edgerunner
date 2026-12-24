<script setup lang="ts">
import { apiErrorOf, describeError } from '~/api/api-error'

/** Says why a ref or path cannot be shown, and where to go instead. */
const props = defineProps<{
  error: unknown
  repositoryId: string
  /** What the user asked for. */
  view: ExplorerView
}>()
const emit = defineEmits<{ retry: [] }>()

const { linkTo } = useRepositoryExplorer(props.repositoryId)

const refName = computed(() => (props.view.ref ? refLabel(props.view.ref) : 'the default branch'))

const problem = computed(() => {
  const { view, error } = props
  const defaultBranch = { label: 'Open the default branch', to: linkTo({}) }
  const failure = apiErrorOf(error)
  if (failure?.fields.some(({ field }) => field === 'path')) {
    return {
      icon: 'i-lucide-file-question-mark',
      title: 'This is not a path inside the repository',
      description: 'Check the link, or look for the file from the root directory.',
      action: { label: 'Open the root directory', to: linkTo({ ref: view.ref }) },
    }
  }
  switch (failure?.code) {
    case 'GIT_REF_NOT_FOUND':
    // Only a malformed ref is left of the fields.
    case 'VALIDATION_FAILED':
      return {
        icon: 'i-lucide-git-branch',
        title: missingRefTitle(view),
        description:
          'It may have been deleted or rewritten in the remote, or it is newer than the last sync.',
        action: defaultBranch,
      }
    case 'GIT_PATH_NOT_FOUND':
      return {
        icon: 'i-lucide-file-question-mark',
        title: `${view.path} is not in ${refName.value}`,
        description:
          'It may have been moved, renamed or deleted, or exists only in another branch.',
        action: { label: 'Open the root directory', to: linkTo({ ref: view.ref }) },
      }
    case 'TRACKED_REPOSITORY_NOT_SYNCED':
      return {
        icon: 'i-lucide-refresh-cw',
        title: 'This repository has not been synced yet',
        description: 'Its code appears here after the first successful sync.',
      }
    case 'GIT_READ_TIMED_OUT':
      return {
        icon: 'i-lucide-clock',
        title: 'Reading the repository took too long',
        description:
          'It may be too large to answer this in time. Open a smaller part, or try again.',
      }
    default:
      return {
        icon: 'i-lucide-circle-alert',
        title: 'The repository could not be read',
        description: describeError(error),
      }
  }
})

function missingRefTitle(view: ExplorerView): string {
  if (view.view === 'commit') return `Commit ${refLabel(view.commit)} is not in this repository`
  if (view.view === 'compare') {
    const base = view.base ? refLabel(view.base) : 'the default branch'
    return `${base} or ${refName.value} is not in this repository`
  }
  const kind = view.ref && isCommitSha(view.ref) ? 'Commit ' : ''
  return `${kind}${refName.value} is not in this repository`
}
</script>

<template>
  <UEmpty
    role="alert"
    variant="naked"
    :icon="problem.icon"
    :title="problem.title"
    :description="problem.description"
    :ui="{ title: 'wrap-anywhere' }"
  >
    <template #actions>
      <UButton v-if="problem.action" v-bind="problem.action" color="neutral" variant="outline" />
      <UButton v-else label="Try again" color="neutral" variant="outline" @click="emit('retry')" />
    </template>
  </UEmpty>
</template>
