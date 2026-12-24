<script setup lang="ts">
/** The history of a ref, or of one path in it. Key it by repository, ref and path. */
const props = defineProps<{
  repositoryId: string
  view: Extract<ExplorerView, { view: 'commits' }>
}>()

const toast = useToast()
const { linkTo, listCommits } = useRepositoryExplorer(props.repositoryId)
const { ref: gitRef, path } = props.view

const {
  data: firstPage,
  error,
  refresh,
} = useAsyncData(`explorer-commits-${props.repositoryId}-${gitRef ?? ''}-${path ?? ''}`, () =>
  listCommits({ ref: gitRef, path }),
)

type CommitPage = NonNullable<typeof firstPage.value>
const olderPages = shallowRef<CommitPage[]>([])
const pages = computed(() => (firstPage.value ? [firstPage.value, ...olderPages.value] : []))
const commits = computed(() => pages.value.flatMap(({ items }) => items))
const nextPageToken = computed(() => pages.value.at(-1)?.nextPageToken)

async function loadOlder() {
  try {
    const page = await listCommits({ path, pageToken: nextPageToken.value })
    olderPages.value = [...olderPages.value, page]
  } catch {
    toast.add({ title: 'The older commits could not load. Try again.', color: 'error' })
  }
}

async function changePath(newPath: string | undefined) {
  await navigateTo(linkTo({ view: 'commits', ref: gitRef, path: newPath }))
}
</script>

<template>
  <div class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <RepositoryExplorerPathFilter :path="path" class="flex-1" @change="changePath" />
      <RepositoryExplorerPermalink
        v-if="firstPage"
        :to="linkTo({ view: 'commits', ref: firstPage.commitSha, path })"
      />
    </div>

    <RepositoryExplorerProblem
      v-if="error"
      :error="error"
      :repository-id="repositoryId"
      :view="view"
      @retry="refresh()"
    />
    <div v-else-if="!firstPage" role="status" aria-label="Loading the commits">
      <USkeleton class="h-64 w-full" />
    </div>
    <template v-else>
      <UEmpty
        v-if="commits.length === 0"
        variant="outline"
        icon="i-lucide-history"
        :title="nextPageToken ? 'No commit found yet' : 'No commit changed this path'"
        :description="
          nextPageToken
            ? 'The newest commits did not change this path. Search the older ones.'
            : 'Check the path, or choose another branch.'
        "
      />
      <ul
        v-else
        role="list"
        aria-label="Commits"
        class="divide-y divide-default rounded-md border border-default"
      >
        <RepositoryExplorerCommitItem
          v-for="commit in commits"
          :key="commit.sha"
          :commit="commit"
          :commit-link="linkTo({ view: 'commit', commit: commit.sha, ref: gitRef, path })"
          :files-link="linkTo({ ref: commit.sha, path })"
        />
      </ul>
      <UButton
        v-if="nextPageToken"
        :label="commits.length === 0 ? 'Search older commits' : 'Load older commits'"
        color="neutral"
        variant="outline"
        loading-auto
        @click="loadOlder"
      />
    </template>
  </div>
</template>
