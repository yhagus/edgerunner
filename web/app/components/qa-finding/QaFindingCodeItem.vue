<script setup lang="ts">
/** Lines of code as they were when the finding was saved, with a link to them at that commit. */
const props = defineProps<{ reference: QaFindingCodeReference }>()

const { can } = useProjectPermissions()
const { hasRef, linkTo } = useRepositoryExplorer(props.reference.repositoryId)

const { repositoryId, commit } = props.reference
const mayReadCode = can('tracked_repositories:read')

// Several references often name the same commit, and share the answer by this key.
const { data: isCommitThere } = useAsyncData(`code-commit-${repositoryId}-${commit}`, async () =>
  mayReadCode && props.reference.available ? await hasRef(commit) : null,
)

const problem = computed(() => {
  if (!props.reference.available) {
    return 'The Tracked Repository was deleted, so this code cannot be opened any more.'
  }
  if (isCommitThere.value === false) {
    return 'This commit is no longer in the Tracked Repository. Its branch was probably deleted or rewritten.'
  }
  return undefined
})

const location = computed(() => codeLocation(props.reference))
const link = computed(() => {
  const { path, startLine, endLine } = props.reference
  return linkTo({ ref: commit, path, lines: { start: startLine, end: endLine } })
})
</script>

<template>
  <li :aria-label="location" class="overflow-hidden rounded-md border border-default">
    <div class="space-y-1 border-b border-default px-3 py-2">
      <p class="font-mono text-xs wrap-anywhere">
        <ULink
          v-if="mayReadCode && !problem"
          :to="link"
          class="font-medium text-highlighted hover:underline"
          >{{ location }}</ULink
        >
        <span v-else class="font-medium text-highlighted">{{ location }}</span>
      </p>
      <p class="text-xs wrap-anywhere text-muted">
        {{ reference.repositoryName
        }}<template v-if="reference.branch">, {{ reference.branch }}</template> at
        <code :title="commit">{{ shortSha(commit) }}</code>
      </p>
      <p v-if="problem" class="flex items-start gap-1.5 text-sm">
        <UIcon name="i-lucide-circle-alert" class="mt-0.5 size-4 shrink-0 text-warning" />
        <span
          >{{ problem }}<template v-if="reference.excerpt"> The copy below stays.</template></span
        >
      </p>
    </div>
    <QaFindingExcerpt v-if="reference.excerpt" :reference="reference" />
    <p v-else class="px-3 py-2 text-sm text-muted">The file is too large to keep a copy.</p>
    <p
      v-if="reference.excerpt && reference.excerptTruncated"
      class="border-t border-default px-3 py-1 text-xs text-muted"
    >
      Shortened. Only the first lines are kept.
    </p>
  </li>
</template>
