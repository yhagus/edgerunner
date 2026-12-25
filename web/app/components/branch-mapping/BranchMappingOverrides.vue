<script setup lang="ts">
/** Overrides the refs that a Target Environment stands for, one per Tracked Repository. */
const props = defineProps<{
  branches: ReturnType<typeof useBranchMappings>
  /** What the user chooses, for screen readers. */
  noun: 'Branch' | 'Ref'
  label: string
  /** Shows without a Tracked Repository. */
  emptyText: string
}>()
/** Refs by the ID of their Tracked Repository. */
const overrides = defineModel<BranchOverrides>({ required: true })
defineSlots<{
  /** Says where the ref of a Tracked Repository comes from. */
  note(props: { mapping: BranchMapping }): unknown
}>()

const { mappings, error, refresh } = props.branches

/** Drops overrides of repositories that are gone too, which the API would refuse. */
function removeOverride(repositoryId: string) {
  const { [repositoryId]: _removed, ...others } = overridesOf(mappings.value ?? [], overrides.value)
  overrides.value = others
}

function overrideRef({ repositoryId, branch }: BranchMapping, chosen: string) {
  removeOverride(repositoryId)
  if (chosen !== branch) overrides.value = { ...overrides.value, [repositoryId]: chosen }
}
</script>

<template>
  <RequestError
    v-if="error"
    title="The branches could not load"
    :error="error"
    @retry="refresh()"
  />
  <div v-else-if="!mappings" role="status" aria-label="Loading the branches">
    <USkeleton class="h-14 w-full" />
  </div>
  <p v-else-if="mappings.length === 0" class="text-sm text-muted">{{ emptyText }}</p>
  <ul
    v-else
    role="list"
    :aria-label="label"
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
        <p class="text-xs text-muted"><slot name="note" :mapping="mapping" /></p>
      </div>
      <div class="flex max-w-full items-center gap-1">
        <UButton
          v-if="overrides[mapping.repositoryId]"
          icon="i-lucide-undo-2"
          color="neutral"
          variant="ghost"
          :aria-label="`Remove the override of ${mapping.repositoryName}`"
          @click="removeOverride(mapping.repositoryId)"
        />
        <RepositoryExplorerRefSelect
          v-if="mapping.status !== 'not_synced'"
          :repository-id="mapping.repositoryId"
          :label="`${noun} of ${mapping.repositoryName}`"
          takes-commits
          :model-value="overrides[mapping.repositoryId] ?? mapping.branch"
          @update:model-value="(chosen) => overrideRef(mapping, chosen)"
        />
      </div>
    </li>
  </ul>
</template>
