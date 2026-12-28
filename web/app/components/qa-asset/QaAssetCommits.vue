<script setup lang="ts">
/** The history of all QA Assets, or of one path. Key it by path. */
const props = defineProps<{ view: Extract<QaAssetView, { view: 'commits' }> }>()

const { can } = useProjectPermissions()
const { linkTo, listCommits, projectId } = useQaAssets()
const { path } = props.view

const {
  data: firstPage,
  error,
  refresh,
} = useAsyncData(`qa-assets-commits-${projectId}-${path ?? ''}`, () => listCommits({ path }))

const { commits, nextPageToken, loadOlder } = useCommitPages(firstPage, (pageToken) =>
  listCommits({ path, pageToken }),
)

const revertOpen = ref(false)
const commitToRevert = shallowRef<QaAssetCommit>()

function handleRevert(commit: QaAssetCommit) {
  commitToRevert.value = commit
  revertOpen.value = true
}

function inGitTerms({ author, committedAt, message, sha }: QaAssetCommit) {
  return { sha, message, author: { name: author.name || 'Unknown author', time: committedAt } }
}

async function changePath(newPath: string | undefined) {
  await navigateTo(linkTo({ view: 'commits', path: newPath }))
}
</script>

<template>
  <div class="space-y-3">
    <RepositoryExplorerPathFilter :path="path" example="tests/api" @change="changePath" />
    <QaAssetProblem v-if="error" :error="error" :view="view" @retry="refresh()" />
    <div v-else-if="!firstPage" role="status" aria-label="Loading the history">
      <USkeleton class="h-64 w-full" />
    </div>
    <CommitHistory
      v-else
      :is-empty="commits.length === 0"
      :has-older="Boolean(nextPageToken)"
      empty-advice="Check the path, or show all files."
      :load-older="loadOlder"
    >
      <RepositoryExplorerCommitItem
        v-for="commit in commits"
        :key="commit.sha"
        :commit="inGitTerms(commit)"
        :commit-link="linkTo({ view: 'commit', commit: commit.sha, path })"
        :files-link="linkTo({ ref: commit.sha, path })"
      >
        <template v-if="commit.chatThreadId" #attribution>
          <ChatThreadReference :thread-id="commit.chatThreadId" />
        </template>
        <template v-if="can('qa_assets:update')" #actions>
          <UTooltip text="Revert this commit">
            <UButton
              icon="i-lucide-undo-2"
              color="neutral"
              variant="ghost"
              :aria-label="`Revert ${shortSha(commit.sha)}`"
              @click="handleRevert(commit)"
            />
          </UTooltip>
        </template>
      </RepositoryExplorerCommitItem>
    </CommitHistory>
    <QaAssetRevert v-model:open="revertOpen" :commit="commitToRevert" />
  </div>
</template>
