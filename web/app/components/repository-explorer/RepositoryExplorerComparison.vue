<script setup lang="ts">
/** What a ref changed since it diverged from a base. Key it by repository, refs and path. */
const props = defineProps<{
  repositoryId: string
  view: Extract<ExplorerView, { view: 'compare' }>
}>()

const { compareRefs, linkTo, permalink } = useRepositoryExplorer(props.repositoryId)
const { base, ref: head, path } = props.view

const { data, error, refresh } = useAsyncData(
  `explorer-compare-${props.repositoryId}-${base ?? ''}-${head ?? ''}-${path ?? ''}`,
  () => compareRefs({ base, head, path }),
)

async function loadFile(filePath: string) {
  if (!data.value) return undefined
  // By SHA, so that the file fits the diff even after another sync.
  const { baseSha, headSha } = data.value
  const { diff } = await compareRefs({ base: baseSha, head: headSha, path: filePath })
  return diff.files.find((file) => file.path === filePath)
}

/** A deleted file is only in the base. */
function fileLink({ change, path: filePath }: GitFileDiff) {
  if (change !== 'deleted') return linkTo({ ref: data.value?.headSha, path: filePath })
  return linkTo({ ref: data.value?.mergeBaseSha || data.value?.baseSha, path: filePath })
}

async function changePath(newPath: string | undefined) {
  await navigateTo(linkTo({ ...props.view, path: newPath }))
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <RepositoryExplorerPathFilter :path="path" class="flex-1" @change="changePath" />
      <RepositoryExplorerPermalink
        v-if="data"
        :to="permalink({ view: 'compare', base: data.baseSha, ref: data.headSha, path })"
      />
    </div>
    <RepositoryExplorerProblem
      v-if="error"
      :error="error"
      :repository-id="repositoryId"
      :view="view"
      @retry="refresh()"
    />
    <div v-else-if="!data" role="status" aria-label="Loading the comparison">
      <USkeleton class="h-64 w-full" />
    </div>
    <template v-else>
      <p class="text-sm text-muted">
        <template v-if="data.mergeBaseSha">
          Changes since both sides had commit <code>{{ shortSha(data.mergeBaseSha) }}</code> in
          common.
        </template>
        <template v-else>Both sides share no history, so they are compared directly.</template>
      </p>
      <RepositoryExplorerDiff
        :diff="data.diff"
        :path="path"
        :load-file="loadFile"
        :file-link="fileLink"
      />
    </template>
  </div>
</template>
