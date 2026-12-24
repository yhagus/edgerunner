<script setup lang="ts">
import { unwrap } from '~/api/api-client'

/**
 * Shows which ref of each Tracked Repository a Test Run records, and overrides
 * them for this run. Key it by environment.
 */
const props = defineProps<{ environmentId: string }>()
/** Refs by the ID of their Tracked Repository. */
const overrides = defineModel<Record<string, string>>({ required: true })

const api = useApi()
const projectId = useProject().value.id
const headingId = useId()

const {
  data: mappings,
  error,
  refresh,
} = useAsyncData(`test-run-refs-${props.environmentId}`, () =>
  unwrap(
    api.GET('/api/v1/projects/{projectId}/target-environments/{environmentId}/branch-mappings', {
      params: { path: { projectId, environmentId: props.environmentId } },
    }),
  ),
)

function overrideRef({ repositoryId, branch }: BranchMapping, chosen: string) {
  const { [repositoryId]: _previous, ...others } = overrides.value
  overrides.value = chosen === branch ? others : { ...others, [repositoryId]: chosen }
}

function noteOf(mapping: BranchMapping): string {
  if (overrides.value[mapping.repositoryId]) {
    return `Instead of ${mapping.branch || 'the default branch'}, for this Test Run only`
  }
  if (mapping.status === 'not_synced') return 'Not synced yet, so it is recorded without a commit'
  if (mapping.status === 'missing') {
    return 'The mapped branch is missing, so it is recorded without a commit'
  }
  return isMapped(mapping) ? 'From the Branch Mapping' : 'The default branch'
}
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-2">
    <div>
      <h3 :id="headingId" class="text-sm font-medium">Code under test</h3>
      <p class="max-w-prose text-sm text-muted">
        Recorded with the result, so that you know which code was tested. This does not deploy
        anything: the tests run against whatever the Target Environment has.
      </p>
    </div>
    <RequestError
      v-if="error"
      title="The branches could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!mappings" role="status" aria-label="Loading the branches">
      <USkeleton class="h-14 w-full" />
    </div>
    <p v-else-if="mappings.length === 0" class="text-sm text-muted">
      This Project has no Tracked Repository.
    </p>
    <ul
      v-else
      role="list"
      :aria-labelledby="headingId"
      class="divide-y divide-default rounded-md border border-default"
    >
      <li
        v-for="mapping in mappings"
        :key="mapping.repositoryId"
        :aria-label="mapping.repositoryName"
        class="flex flex-wrap items-center justify-between gap-2 px-3 py-2"
      >
        <div class="min-w-0">
          <p class="text-sm font-medium wrap-anywhere text-highlighted">
            {{ mapping.repositoryName }}
          </p>
          <p class="text-xs text-muted">{{ noteOf(mapping) }}</p>
        </div>
        <div v-if="mapping.status !== 'not_synced'" class="flex max-w-full items-center gap-1">
          <UButton
            v-if="overrides[mapping.repositoryId]"
            icon="i-lucide-undo-2"
            color="neutral"
            variant="ghost"
            :aria-label="`Remove the override of ${mapping.repositoryName}`"
            @click="overrideRef(mapping, mapping.branch)"
          />
          <RepositoryExplorerRefSelect
            :repository-id="mapping.repositoryId"
            :label="`Ref of ${mapping.repositoryName}`"
            takes-commits
            :model-value="overrides[mapping.repositoryId] ?? mapping.branch"
            @update:model-value="(chosen) => overrideRef(mapping, chosen)"
          />
        </div>
      </li>
    </ul>
  </section>
</template>
