<script setup lang="ts">
/** The file or directory at one path of a commit. Key it by path. */
const props = defineProps<{
  repositoryId: string
  root: GitTree
  view: Extract<ExplorerView, { view?: 'files' }>
}>()

const { linkTo, readPath } = useRepositoryExplorer(props.repositoryId)
const { commitSha } = props.root
const path = props.view.path ?? ''

const {
  data: content,
  error,
  refresh,
} = useAsyncData(
  `explorer-path-${props.repositoryId}-${commitSha}-${path}`,
  async (): Promise<PathContent> =>
    path ? readPath({ ref: commitSha, path }) : { kind: 'directory', tree: props.root },
)

const breadcrumbs = computed(() => {
  const names = path ? path.split('/') : []
  const ancestors = names.map((name, index) => ({
    label: name,
    to: linkTo({ ref: props.view.ref, path: names.slice(0, index + 1).join('/') }),
  }))
  return [{ label: 'Root', to: linkTo({ ref: props.view.ref }) }, ...ancestors]
})

/** Selecting lines is no step to go back to, so it replaces the address. */
async function selectLines(lines: LineRange | undefined) {
  await navigateTo(linkTo({ ref: props.view.ref, path, lines }), { replace: true })
}
</script>

<template>
  <section
    class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-md border border-default"
  >
    <div class="flex items-center gap-2 border-b border-default px-3 py-1.5">
      <UBreadcrumb
        :items="breadcrumbs"
        class="min-w-0 flex-1"
        :ui="{
          list: 'flex-wrap',
          link: 'font-mono text-xs',
          linkLabel: 'whitespace-normal wrap-anywhere',
        }"
      />
      <UButton
        v-if="path"
        label="History"
        icon="i-lucide-history"
        color="neutral"
        variant="outline"
        :to="linkTo({ view: 'commits', ref: view.ref, path })"
        :ui="{ label: 'max-sm:sr-only' }"
      />
      <RepositoryExplorerPermalink :to="linkTo({ ref: commitSha, path, lines: view.lines })" />
    </div>

    <RepositoryExplorerProblem
      v-if="error"
      :error="error"
      :repository-id="repositoryId"
      :view="view"
      @retry="refresh()"
    />
    <div v-else-if="!content" role="status" aria-label="Loading" class="flex-1 p-3">
      <USkeleton class="h-40 w-full" />
    </div>
    <RepositoryExplorerDirectory
      v-else-if="content.kind === 'directory'"
      :tree="content.tree"
      :link-to-path="(entryPath) => linkTo({ ref: view.ref, path: entryPath })"
    />
    <RepositoryExplorerFile
      v-else-if="content.kind === 'file'"
      :file="content.file"
      :lines="view.lines"
      @update:lines="selectLines"
    />
    <UEmpty
      v-else
      variant="naked"
      icon="i-lucide-folder-git-2"
      title="This is a submodule"
      description="Its code is in another repository. Register that one as a Tracked Repository to read it."
    />
  </section>
</template>
