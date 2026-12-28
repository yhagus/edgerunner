<script setup lang="ts">
import { useExplorerNavigation } from '~/composables/useExplorerNavigation'

const props = defineProps<{ docked?: boolean; manage?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const managing = ref(props.manage)
const {
  query,
  link,
  docked: sidebarOpen,
  expanded,
  rememberHost,
  minimizeTo,
} = useExplorerNavigation()
const projectId = useProject().value.id

const { repositories, error, refresh } = useTrackedRepositories(projectId)

const empty = computed(() => !error.value && repositories.value?.length === 0)
const { can } = useProjectPermissions()
const view = computed(() => explorerViewOf(query.value))
const repository = computed(() =>
  query.value.repo
    ? repositories.value?.find(({ id }) => id === query.value.repo)
    : repositories.value?.[0],
)
const fullPage = computed(() => ({ path: `/projects/${projectId}/explorer`, query: query.value }))

function onManageChange(open: boolean) {
  managing.value = open
  if (!open && props.manage) void navigateTo(fullPage.value, { replace: true })
}

/** Another place is another component. Only the files keep their tree when the path changes. */
const viewKey = computed(() => {
  const { repo, view: name, ref: gitRef, base, commit, path } = query.value
  const isFiles = view.value.view === 'files'
  return JSON.stringify([repo, name, gitRef, base, commit, isFiles ? undefined : path])
})

// A shared link must name its repository, also when the first one was implied.
watch(
  [repositories, () => query.value.repo],
  async ([loaded, repositoryId]) => {
    const [first] = loaded ?? []
    if (
      first &&
      !repositoryId &&
      !props.manage &&
      (props.docked ? sidebarOpen.value : expanded.value)
    ) {
      await navigateTo(link(projectId, first.id, view.value), { replace: true })
    }
  },
  { immediate: true },
)
</script>

<template>
  <div data-explorer class="@container/explorer flex min-h-0 flex-1 flex-col">
    <div class="flex shrink-0 flex-wrap items-center gap-2 pb-4">
      <h2 class="flex flex-1 items-center gap-2 text-sm font-semibold text-highlighted">
        <UIcon name="i-lucide-folder-code" class="size-4" /> Explorer
      </h2>
      <UButton
        v-if="!empty"
        label="Remote Repository"
        icon="i-lucide-folder-git-2"
        color="neutral"
        variant="outline"
        @click="managing = true"
      />
      <template v-if="docked">
        <UButton
          :to="fullPage"
          icon="i-lucide-maximize-2"
          color="neutral"
          variant="ghost"
          aria-label="Expand Explorer"
          title="Expand Explorer"
          @click="rememberHost"
        />
        <UButton
          icon="i-lucide-x"
          color="neutral"
          variant="ghost"
          aria-label="Close Explorer"
          @click="emit('close')"
        />
      </template>
      <UButton
        v-else-if="minimizeTo"
        :to="minimizeTo"
        icon="i-lucide-minimize-2"
        color="neutral"
        variant="ghost"
        aria-label="Minimize Explorer"
        title="Minimize Explorer"
      />
    </div>
    <UModal
      :open="managing"
      title="Remote Repository"
      :ui="{ content: 'max-w-3xl' }"
      @update:open="onManageChange"
    >
      <template #body>
        <TrackedRepositoryList :repositories="repositories" :error="error" :refresh="refresh" />
      </template>
    </UModal>
    <div class="flex min-h-0 flex-1 flex-col overflow-auto">
      <RequestError
        v-if="error"
        title="The remote repositories could not load"
        :error="error"
        @retry="refresh()"
      />
      <div v-else-if="!repositories" role="status" aria-label="Loading remote repositories">
        <USkeleton class="h-64 w-full" />
      </div>
      <div v-else-if="empty" class="my-auto flex flex-col items-center px-4 py-10 text-center">
        <UIcon name="i-lucide-folder-git-2" class="mb-4 size-9 text-muted" />
        <h3 class="text-base font-medium text-highlighted">No repositories yet</h3>
        <p class="mt-1.5 max-w-64 text-sm text-muted">
          {{
            can('tracked_repositories:create')
              ? 'Connect a Git repository to browse files, commits and branches.'
              : 'Your team’s repositories will appear here.'
          }}
        </p>
        <UButton
          label="Remote Repository"
          :icon="can('tracked_repositories:create') ? 'i-lucide-plus' : 'i-lucide-folder-git-2'"
          color="neutral"
          variant="outline"
          size="md"
          class="mt-5"
          @click="managing = true"
        />
      </div>
      <div
        v-else
        class="flex flex-1 flex-col gap-4"
        :class="{ 'min-h-0': repository && view.view === 'files' }"
      >
        <RepositoryExplorerHeader
          :project-id="projectId"
          :repositories="repositories"
          :repository="repository"
          :view="view"
        />
        <UEmpty
          v-if="!repository"
          role="alert"
          variant="outline"
          icon="i-lucide-folder-git-2"
          title="This Tracked Repository is not in the Project"
          description="It may have been deleted. Choose another one above."
        />
        <RepositoryExplorerUnsynced v-else-if="!repository.lastSyncedAt" :repository="repository" />
        <RepositoryExplorerCommits
          v-else-if="view.view === 'commits'"
          :key="viewKey"
          :repository-id="repository.id"
          :view="view"
        />
        <RepositoryExplorerCommit
          v-else-if="view.view === 'commit'"
          :key="viewKey"
          :repository-id="repository.id"
          :view="view"
        />
        <RepositoryExplorerComparison
          v-else-if="view.view === 'compare'"
          :key="viewKey"
          :repository-id="repository.id"
          :view="view"
        />
        <RepositoryExplorerFiles
          v-else
          :key="viewKey"
          :repository-id="repository.id"
          :view="view"
        />
      </div>
    </div>
  </div>
</template>
