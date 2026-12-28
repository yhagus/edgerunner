<script setup lang="ts">
/** One commit and what it changed. Key it by commit and path. */
const props = defineProps<{ view: Extract<QaAssetView, { view: 'commit' }> }>()

const { can } = useProjectPermissions()
const { linkTo, projectId, readCommitDiff } = useQaAssets()
const { commit: requestedSha, path } = props.view

const { data, error, refresh } = useAsyncData(
  `qa-assets-commit-${projectId}-${requestedSha}-${path ?? ''}`,
  () => readCommitDiff(requestedSha, path),
)

const revertOpen = ref(false)

const messageBody = computed(() =>
  data.value?.commit.message.split('\n').slice(1).join('\n').trim(),
)

async function loadFile(filePath: string) {
  const { diff } = await readCommitDiff(requestedSha, filePath)
  return diff.files.find((file) => file.path === filePath)
}

/** A deleted file is only in the parent. */
function fileLink({ change, path: filePath }: GitFileDiff) {
  const { parentSha, sha } = data.value?.commit ?? {}
  return linkTo({ ref: change === 'deleted' ? parentSha : sha, path: filePath })
}

async function changePath(newPath: string | undefined) {
  await navigateTo(linkTo({ ...props.view, path: newPath }))
}
</script>

<template>
  <QaAssetProblem v-if="error" :error="error" :view="view" @retry="refresh()" />
  <div v-else-if="!data" role="status" aria-label="Loading the commit" class="space-y-3">
    <USkeleton class="h-16 w-full" />
    <USkeleton class="h-64 w-full" />
  </div>
  <div v-else class="space-y-4">
    <div class="space-y-2 rounded-md border border-default p-3">
      <div class="flex flex-wrap items-start justify-between gap-2">
        <h2 class="min-w-0 flex-1 basis-60 font-semibold wrap-anywhere text-highlighted">
          {{ commitSubject(data.commit) }}
        </h2>
        <div class="flex gap-2">
          <UButton
            label="Browse files"
            icon="i-lucide-folder-code"
            color="neutral"
            variant="outline"
            :to="linkTo({ ref: data.commit.sha })"
          />
          <UButton
            v-if="can('qa_assets:update')"
            label="Revert"
            icon="i-lucide-undo-2"
            color="neutral"
            variant="outline"
            @click="revertOpen = true"
          />
        </div>
      </div>
      <pre
        v-if="messageBody"
        class="max-h-64 overflow-y-auto font-mono text-xs wrap-anywhere whitespace-pre-wrap"
        >{{ messageBody }}</pre>
      <p class="text-xs text-muted">
        {{ data.commit.author.name || 'Unknown author' }}
        <ChatThreadReference
          v-if="data.commit.chatThreadId"
          :thread-id="data.commit.chatThreadId"
        />
        ·
        <NuxtTime :datetime="data.commit.committedAt" date-style="medium" time-style="short" />
        · <code class="break-all">{{ data.commit.sha }}</code>
      </p>
      <p v-if="data.commit.revertedSha" class="text-xs text-muted">
        Reverts commit
        <NuxtLink
          :to="linkTo({ view: 'commit', commit: data.commit.revertedSha })"
          class="font-mono text-primary hover:underline"
          >{{ shortSha(data.commit.revertedSha) }}</NuxtLink
        >
      </p>
    </div>

    <RepositoryExplorerPathFilter :path="path" example="tests/api" @change="changePath" />
    <RepositoryExplorerDiff
      :diff="data.diff"
      :path="path"
      :load-file="loadFile"
      :file-link="fileLink"
    />
    <QaAssetRevert v-model:open="revertOpen" :commit="data.commit" />
  </div>
</template>
