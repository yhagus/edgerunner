<script setup lang="ts">
/** The history of a ref, or of one path in it. Key it by repository, ref and path. */
const props = defineProps<{
  repositoryId: string
  view: Extract<ExplorerView, { view: 'commits' }>
}>()

const { linkTo, permalink, listCommits } = useRepositoryExplorer(props.repositoryId)
const { ref: gitRef, path } = props.view

const {
  data: firstPage,
  error,
  refresh,
} = useAsyncData(`explorer-commits-${props.repositoryId}-${gitRef ?? ''}-${path ?? ''}`, () =>
  listCommits({ ref: gitRef, path }),
)

const { commits, nextPageToken, loadOlder } = useCommitPages(firstPage, (pageToken) =>
  listCommits({ path, pageToken }),
)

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
        :to="permalink({ view: 'commits', ref: firstPage.commitSha, path })"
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
    <CommitHistory
      v-else
      :is-empty="commits.length === 0"
      :has-older="Boolean(nextPageToken)"
      empty-advice="Check the path, or choose another branch."
      :load-older="loadOlder"
    >
      <RepositoryExplorerCommitItem
        v-for="commit in commits"
        :key="commit.sha"
        :commit="commit"
        :commit-link="linkTo({ view: 'commit', commit: commit.sha, ref: gitRef, path })"
        :files-link="linkTo({ ref: commit.sha, path })"
      />
    </CommitHistory>
  </div>
</template>
