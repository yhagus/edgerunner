<script setup lang="ts">
import { apiErrorOf, describeError } from '~/api/api-error'

/** Says why a commit or path cannot be shown, and where to go instead. */
const props = defineProps<{
  error: unknown
  /** What the user asked for. */
  view: QaAssetView
}>()
const emit = defineEmits<{ retry: [] }>()

const { linkTo } = useQaAssets()

const problem = computed(() => {
  const { error, view } = props
  const openLatest = { label: 'Open the latest version', to: linkTo({}) }
  const failure = apiErrorOf(error)
  if (failure?.fields.some(({ field }) => field === 'path')) {
    return {
      icon: 'i-lucide-file-question-mark',
      title: 'This is not a path inside the QA Assets',
      description: 'Check the link, or look for the file from the root folder.',
      action: openLatest,
    }
  }
  switch (failure?.code) {
    case 'GIT_REF_NOT_FOUND':
    // Only a malformed commit is left of the fields.
    case 'VALIDATION_FAILED':
      return {
        icon: 'i-lucide-git-commit-horizontal',
        title: `Commit ${shortSha(commitOf(view))} is not in the history of these QA Assets`,
        description: 'Check the link, or look for the change in the history.',
        action: { label: 'Open the history', to: linkTo({ view: 'commits' }) },
      }
    case 'GIT_PATH_NOT_FOUND':
      return {
        icon: 'i-lucide-file-question-mark',
        title: `${view.path} is not in ${commitOf(view) ? `commit ${shortSha(commitOf(view))}` : 'the latest version'}`,
        description: 'It may have been moved or deleted. Its history shows what happened.',
        action: {
          label: 'Open its history',
          to: linkTo({ view: 'commits', path: view.path }),
        },
      }
    case 'GIT_READ_TIMED_OUT':
      return {
        icon: 'i-lucide-clock',
        title: 'Reading the QA Assets took too long',
        description: 'Open a smaller part, or try again.',
      }
    default:
      return {
        icon: 'i-lucide-circle-alert',
        title: 'The QA Assets could not be read',
        description: describeError(error),
      }
  }
})

function commitOf(view: QaAssetView): string {
  if (view.view === 'commit') return view.commit
  return ('ref' in view && view.ref) || ''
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
