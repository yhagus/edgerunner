<script setup lang="ts">
const props = defineProps<{
  repositories?: TrackedRepository[]
  error: unknown
  refresh: () => Promise<unknown>
}>()

const api = useApi()
const toast = useToast()
const { can, askOwner } = useProjectPermissions()
const { can: canOutsideProjects } = usePermissions()
const projectId = useProject().value.id

const emptyText = computed(() =>
  can('tracked_repositories:create')
    ? 'Register the repositories of this product, such as its web frontend and its API backend.'
    : askOwner('register the repositories of this product'),
)

const { data: gitCredentials, refresh: refreshGitCredentials } = useGitCredentials()

const formOpen = ref(false)
const editedRepository = ref<TrackedRepository>()
const deletionOpen = ref(false)
const deletedRepository = ref<TrackedRepository>()

function openForm(repository?: TrackedRepository) {
  editedRepository.value = repository
  formOpen.value = true
  // Somebody may have added one since this page opened.
  void refreshGitCredentials()
}

function handleDelete(repository: TrackedRepository) {
  deletedRepository.value = repository
  deletionOpen.value = true
}

async function deleteRepository() {
  if (!deletedRepository.value) return
  const { id, name } = deletedRepository.value
  await api.DELETE('/api/v1/projects/{projectId}/tracked-repositories/{id}', {
    params: { path: { projectId, id } },
  })
  await props.refresh()
  toast.add({ title: `Deleted ${name}`, color: 'success' })
}

function gitCredentialName({ gitCredentialId }: TrackedRepository): string | undefined {
  return gitCredentials.value.find(({ id }) => id === gitCredentialId)?.name
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <p class="min-w-48 flex-1 text-sm text-muted">
        Read-only copies of the product's code. They also sync on a schedule.
      </p>
      <UButton
        v-if="canOutsideProjects('git_credentials:read')"
        to="/admin/git-credentials"
        label="Git Credentials"
        icon="i-lucide-key-round"
        color="neutral"
        variant="ghost"
      />
      <UButton
        v-if="can('tracked_repositories:create')"
        class="shrink-0"
        label="Register repository"
        icon="i-lucide-plus"
        @click="openForm()"
      />
    </div>

    <RequestError
      v-if="error"
      title="The remote repositories could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!repositories" role="status" aria-label="Loading remote repositories">
      <USkeleton class="h-32 w-full" />
    </div>
    <UEmpty
      v-else-if="repositories.length === 0"
      variant="outline"
      icon="i-lucide-folder-git-2"
      title="No remote repositories yet"
      :description="emptyText"
    />
    <ul v-else role="list" class="divide-y divide-default rounded-md border border-default">
      <TrackedRepositoryItem
        v-for="repository in repositories"
        :key="repository.id"
        :repository="repository"
        :git-credential-name="gitCredentialName(repository)"
        @sync-requested="refresh()"
        @edit="openForm(repository)"
        @delete="handleDelete(repository)"
      />
    </ul>

    <TrackedRepositoryForm
      v-model:open="formOpen"
      :project-id="projectId"
      :repository="editedRepository"
      :git-credentials="gitCredentials"
      @saved="refresh()"
    />
    <ConfirmModal
      v-model:open="deletionOpen"
      :title="`Delete ${deletedRepository?.name}?`"
      description="The platform forgets this remote repository and deletes its synced branches and commits. The remote Git repository stays as it is."
      confirm-label="Delete"
      :action="deleteRepository"
    />
  </div>
</template>
