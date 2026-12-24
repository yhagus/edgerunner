<script setup lang="ts">
definePageMeta({
  permission: 'tracked_repositories:read',
  navigation: {
    section: 'project',
    label: 'Repository Explorer',
    icon: 'i-lucide-folder-code',
    order: 50,
  },
})

/** The address holds the whole state, see `explorerLink`. */
const route = useRoute()
const projectId = useProject().value.id

const { repositories, error, refresh } = useTrackedRepositories(projectId)

const view = computed(() => explorerViewOf(route.query))
const repository = computed(() => repositories.value?.find(({ id }) => id === route.query.repo))

/** Another place is another component. Only the files keep their tree when the path changes. */
const viewKey = computed(() => {
  const { repo, view: name, ref: gitRef, base, commit, path } = route.query
  const isFiles = view.value.view === 'files'
  return JSON.stringify([repo, name, gitRef, base, commit, isFiles ? undefined : path])
})

// A shared link must name its repository, also when the first one was implied.
watch(
  [repositories, () => route.query.repo],
  async ([loaded, repositoryId]) => {
    const [first] = loaded ?? []
    if (first && !repositoryId) {
      await navigateTo(explorerLink(projectId, first.id, view.value), { replace: true })
    }
  },
  { immediate: true },
)
</script>

<template>
  <RequestError
    v-if="error"
    title="The Tracked Repositories could not load"
    :error="error"
    @retry="refresh()"
  />
  <div v-else-if="!repositories" role="status" aria-label="Loading Tracked Repositories">
    <USkeleton class="h-64 w-full" />
  </div>
  <UEmpty
    v-else-if="repositories.length === 0"
    variant="outline"
    icon="i-lucide-folder-git-2"
    title="No Tracked Repositories yet"
    description="Register the repositories of this product to read their code here."
    :actions="[
      {
        label: 'Open Tracked Repositories',
        color: 'neutral',
        variant: 'outline',
        to: `/projects/${projectId}/tracked-repositories`,
      },
    ]"
  />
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
    <RepositoryExplorerFiles v-else :key="viewKey" :repository-id="repository.id" :view="view" />
  </div>
</template>
