<script setup lang="ts">
import { unwrap } from '~/api/api-client'

/**
 * Shows which branch of each Tracked Repository the agent reads, and overrides
 * them for one Chat Thread. Key it by environment.
 */
const props = defineProps<{ environmentId: string }>()
/** Refs by the ID of their Tracked Repository. */
const overrides = defineModel<Record<string, string>>({ required: true })

const api = useApi()
const projectId = useProject().value.id
const open = ref(false)

const {
  data: mappings,
  error,
  refresh,
} = useAsyncData(`chat-branches-${props.environmentId}`, () =>
  unwrap(
    api.GET('/api/v1/projects/{projectId}/target-environments/{environmentId}/branch-mappings', {
      params: { path: { projectId, environmentId: props.environmentId } },
    }),
  ),
)

// A sync may have finished since.
watch(open, (isOpen) => isOpen && refresh())

const overrideCount = computed(
  () => mappings.value?.filter(({ repositoryId }) => overrides.value[repositoryId]).length ?? 0,
)
const label = computed(() => {
  if (overrideCount.value === 0) return 'Branches'
  return overrideCount.value === 1 ? '1 override' : `${overrideCount.value} overrides`
})

/** Drops overrides of repositories that are gone, which the API would refuse. */
function knownOverrides(): Record<string, string> {
  const known = new Set(mappings.value?.map(({ repositoryId }) => repositoryId))
  return Object.fromEntries(Object.entries(overrides.value).filter(([id]) => known.has(id)))
}

function overrideRef({ repositoryId, branch }: BranchMapping, chosen: string) {
  if (chosen === branch) resetRef(repositoryId)
  else overrides.value = { ...knownOverrides(), [repositoryId]: chosen }
}

function resetRef(repositoryId: string) {
  const { [repositoryId]: _removed, ...others } = knownOverrides()
  overrides.value = others
}
</script>

<template>
  <UModal
    v-model:open="open"
    title="Branches for this Chat Thread"
    description="An override counts for this Chat Thread only, from the next prompt on. The Branch Mappings of the Target Environment stay as they are."
    :ui="{ footer: 'justify-end' }"
  >
    <UButton
      icon="i-lucide-git-branch"
      :color="overrideCount > 0 ? 'primary' : 'neutral'"
      variant="ghost"
      class="shrink-0"
    >
      <span class="@sm:@max-2xl:sr-only">{{ label }}</span>
    </UButton>
    <template #body>
      <RequestError
        v-if="error"
        title="The branches could not load"
        :error="error"
        @retry="refresh()"
      />
      <div v-else-if="!mappings" role="status" aria-label="Loading the branches">
        <USkeleton class="h-16 w-full" />
      </div>
      <p v-else-if="mappings.length === 0" class="text-sm text-muted">
        This Project has no Tracked Repository, so the agent has no code to read.
      </p>
      <ul v-else role="list" aria-label="Tracked Repositories" class="divide-y divide-default">
        <li
          v-for="mapping in mappings"
          :key="mapping.repositoryId"
          :aria-label="mapping.repositoryName"
          class="flex flex-wrap items-center justify-between gap-2 py-3 first:pt-0 last:pb-0"
        >
          <div class="min-w-0">
            <p class="font-medium wrap-anywhere text-highlighted">{{ mapping.repositoryName }}</p>
            <p class="text-xs text-muted">
              <template v-if="overrides[mapping.repositoryId]">
                Instead of {{ mapping.branch || 'the default branch' }}
              </template>
              <template v-else-if="mapping.status === 'missing'">
                The mapped branch is missing. Choose another one.
              </template>
              <template v-else>As the Target Environment has it</template>
            </p>
          </div>
          <p v-if="mapping.status === 'not_synced'" class="text-sm text-muted">Not synced yet</p>
          <div v-else class="flex max-w-full items-center gap-1">
            <UButton
              v-if="overrides[mapping.repositoryId]"
              icon="i-lucide-undo-2"
              color="neutral"
              variant="ghost"
              :aria-label="`Remove the override of ${mapping.repositoryName}`"
              @click="resetRef(mapping.repositoryId)"
            />
            <RepositoryExplorerRefSelect
              :repository-id="mapping.repositoryId"
              :label="`Branch of ${mapping.repositoryName}`"
              takes-commits
              :model-value="overrides[mapping.repositoryId] ?? mapping.branch"
              @update:model-value="(chosen) => overrideRef(mapping, chosen)"
            />
          </div>
        </li>
      </ul>
    </template>
    <template #footer>
      <UButton label="Done" @click="open = false" />
    </template>
  </UModal>
</template>
