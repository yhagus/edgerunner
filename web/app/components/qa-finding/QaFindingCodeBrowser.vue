<script setup lang="ts">
/** Picks lines of code in one repository. Key it by repository and ref. */
const props = defineProps<{
  repository: Pick<TrackedRepository, 'id' | 'name'>
  /** A branch, tag or commit. */
  gitRef: string
}>()
const emit = defineEmits<{ pick: [reference: LinkedCode] }>()

const errorMessages = {
  GIT_REF_NOT_FOUND: 'This branch, tag or commit is not in the repository.',
  GIT_READ_TIMED_OUT: 'Reading the repository took too long. Try again.',
}

const { branchOf, readTree } = useRepositoryExplorer(props.repository.id)

const {
  data: snapshot,
  error,
  refresh,
} = useAsyncData(`qa-finding-code-${useId()}`, async () => {
  const [root, branch] = await Promise.all([
    readTree({ ref: props.gitRef }),
    branchOf(props.gitRef),
  ])
  return { root, branch }
})

function handlePick(path: string, lines: LineRange) {
  if (!snapshot.value) return
  emit('pick', {
    repositoryId: props.repository.id,
    repositoryName: props.repository.name,
    branch: snapshot.value.branch ?? '',
    commit: snapshot.value.root.commitSha,
    path,
    startLine: lines.start,
    endLine: lines.end,
    available: true,
  })
}
</script>

<template>
  <RequestError
    v-if="error"
    title="The files could not load"
    :error="error"
    :error-messages="errorMessages"
    @retry="refresh()"
  />
  <USkeleton v-else-if="!snapshot" role="status" aria-label="Loading the files" class="flex-1" />
  <QaFindingCodeFiles
    v-else
    :repository-id="repository.id"
    :root="snapshot.root"
    @pick="handlePick"
  />
</template>
