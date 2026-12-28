<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** Picks lines of code in a dialog that works like the Repository Explorer. */
defineProps<{ disabled?: boolean }>()
const emit = defineEmits<{ pick: [reference: LinkedCode] }>()

const projectId = useProject().value.id
const { repositories, error } = useTrackedRepositories(projectId)
const { can, askOwner } = useProjectPermissions()

const emptyText = computed(() =>
  can('tracked_repositories:create')
    ? 'Register one in Remote Repository to refer to its code.'
    : `${askOwner('register one')} Then you can refer to its code.`,
)

/** Only synced ones have code to pick. */
const syncedRepositories = computed(() =>
  (repositories.value ?? []).filter(({ lastSyncedAt }) => lastSyncedAt),
)
const repositoryItems = computed(() =>
  syncedRepositories.value.map(({ id, name }) => ({ label: name, value: id })),
)

const open = ref(false)
const chosenRepositoryId = ref<string>()
const chosenRef = ref<string>()

const repository = computed(
  () =>
    syncedRepositories.value.find(({ id }) => id === chosenRepositoryId.value) ??
    syncedRepositories.value[0],
)
const shownRef = computed(() => chosenRef.value ?? repository.value?.defaultBranch ?? '')

function chooseRepository(id: string) {
  chosenRepositoryId.value = id
  // Refs of one repository mean nothing in another.
  chosenRef.value = undefined
}

function handlePick(reference: LinkedCode) {
  emit('pick', reference)
  open.value = false
}
</script>

<template>
  <UModal
    v-model:open="open"
    title="Add code"
    description="Open a file and click a line number. Hold Shift for a range."
    :ui="{ content: 'h-[85dvh] max-w-5xl', body: 'flex min-h-0 flex-col gap-3' }"
  >
    <UButton
      label="Add code"
      icon="i-lucide-file-code"
      color="neutral"
      variant="outline"
      :disabled="disabled"
    />
    <template #body>
      <UAlert
        v-if="error"
        role="alert"
        color="error"
        variant="subtle"
        title="The Tracked Repositories could not load"
        :description="describeError(error)"
      />
      <USkeleton
        v-else-if="!repositories"
        role="status"
        aria-label="Loading Tracked Repositories"
        class="flex-1"
      />
      <UEmpty
        v-else-if="!repository"
        variant="naked"
        icon="i-lucide-folder-git-2"
        title="This Project has no synced Tracked Repository"
        :description="emptyText"
      />
      <template v-else>
        <div class="flex flex-wrap items-center gap-2">
          <USelectMenu
            :model-value="repository.id"
            :items="repositoryItems"
            value-key="value"
            icon="i-lucide-folder-git-2"
            :aria-label="`Repository: ${repository.name}`"
            :search-input="{ placeholder: 'Find a repository' }"
            class="w-56 max-w-full"
            @update:model-value="chooseRepository"
          />
          <RepositoryExplorerRefSelect
            :key="repository.id"
            :model-value="shownRef"
            :repository-id="repository.id"
            label="Branch, tag or commit"
            takes-commits
            @update:model-value="(ref) => (chosenRef = ref)"
          />
        </div>
        <QaFindingCodeBrowser
          :key="`${repository.id} ${shownRef}`"
          :repository="repository"
          :git-ref="shownRef"
          @pick="handlePick"
        />
      </template>
    </template>
  </UModal>
</template>
