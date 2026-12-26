<script setup lang="ts">
/** One commit and what it changed. Key it by repository, commit and path. */
const props = defineProps<{
  repositoryId: string
  view: Extract<ExplorerView, { view: 'commit' }>
}>()

const { linkTo, permalink, readCommitDiff } = useRepositoryExplorer(props.repositoryId)
const { commit: requestedSha, path } = props.view

const { data, error, refresh } = useAsyncData(
  `explorer-commit-${props.repositoryId}-${requestedSha}-${path ?? ''}`,
  () => readCommitDiff({ ref: requestedSha, path }),
)

const messageBody = computed(() =>
  data.value?.commit.message.split('\n').slice(1).join('\n').trim(),
)

async function loadFile(filePath: string) {
  const { diff } = await readCommitDiff({ ref: requestedSha, path: filePath })
  return diff.files.find((file) => file.path === filePath)
}

/** A deleted file is only in the parent. */
function fileLink({ change, path: filePath }: GitFileDiff) {
  const sha = change === 'deleted' ? data.value?.baseSha : data.value?.commit.sha
  return linkTo({ ref: sha, path: filePath })
}

async function changePath(newPath: string | undefined) {
  await navigateTo(linkTo({ ...props.view, path: newPath }))
}
</script>

<template>
  <RepositoryExplorerProblem
    v-if="error"
    :error="error"
    :repository-id="repositoryId"
    :view="view"
    @retry="refresh()"
  />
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
          <RepositoryExplorerPermalink
            :to="permalink({ view: 'commit', commit: data.commit.sha, ref: data.commit.sha, path })"
          />
        </div>
      </div>
      <pre
        v-if="messageBody"
        class="max-h-64 overflow-y-auto font-mono text-xs wrap-anywhere whitespace-pre-wrap"
        >{{ messageBody }}</pre>
      <p class="text-xs text-muted">
        {{ data.commit.author.name }}
        <template v-if="data.commit.author.time">
          ·
          <NuxtTime :datetime="data.commit.author.time" date-style="medium" time-style="short" />
        </template>
        · <code class="break-all">{{ data.commit.sha }}</code>
      </p>
      <p v-if="data.commit.parentShas.length > 0" class="text-xs text-muted">
        {{ data.commit.parentShas.length === 1 ? 'Parent' : 'Compared with the first of parents' }}
        <template v-for="sha in data.commit.parentShas" :key="sha">
          {{ ' ' }}
          <NuxtLink
            :to="linkTo({ view: 'commit', commit: sha, ref: view.ref })"
            class="font-mono text-primary hover:underline"
            >{{ shortSha(sha) }}</NuxtLink
          >
        </template>
      </p>
    </div>

    <RepositoryExplorerPathFilter :path="path" @change="changePath" />
    <RepositoryExplorerDiff
      :diff="data.diff"
      :path="path"
      :load-file="loadFile"
      :file-link="fileLink"
    />
  </div>
</template>
