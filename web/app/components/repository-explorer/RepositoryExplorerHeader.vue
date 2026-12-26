<script setup lang="ts">
import { useExplorerNavigation } from '~/composables/useExplorerNavigation'

/** Switches between repositories, refs and views. */
const props = defineProps<{
  projectId: string
  repositories: TrackedRepository[]
  /** None when the link names one that is gone. */
  repository?: TrackedRepository
  view: ExplorerView
}>()

const { link } = useExplorerNavigation()
const repositoryItems = computed(() =>
  props.repositories.map(({ id, name }) => ({ label: name, value: id })),
)

async function openRepository(repositoryId: string) {
  // Refs and paths of one repository mean nothing in another.
  await navigateTo(link(props.projectId, repositoryId, {}))
}

async function openRef(ref: string) {
  if (!props.repository) return
  // Lines of one version mean nothing in another.
  const target =
    props.view.view === 'files' ? { ref, path: props.view.path } : { ...props.view, ref }
  await navigateTo(link(props.projectId, props.repository.id, target))
}

async function openComparison(base?: string, ref?: string) {
  if (!props.repository) return
  const { path } = props.view
  const target = { view: 'compare' as const, base, ref, path }
  await navigateTo(link(props.projectId, props.repository.id, target))
}

const tabs = computed(() => {
  const { repository, view, projectId } = props
  if (!repository?.lastSyncedAt) return []
  const { ref, path } = view
  const linkTo = (target: ExplorerView) => link(projectId, repository.id, target)
  const isHistory = view.view === 'commits' || view.view === 'commit'
  const isCompare = view.view === 'compare'
  return [
    {
      label: 'Files',
      icon: 'i-lucide-files',
      to: linkTo({ ref, path }),
      isCurrent: !isHistory && !isCompare,
    },
    {
      label: 'Commits',
      icon: 'i-lucide-history',
      to: linkTo({ view: 'commits', ref }),
      isCurrent: isHistory,
    },
    {
      label: 'Compare',
      icon: 'i-lucide-git-compare',
      to: linkTo({ view: 'compare', ref }),
      isCurrent: isCompare,
    },
  ]
})
</script>

<template>
  <div class="flex flex-wrap items-center gap-2">
    <USelectMenu
      :model-value="repository?.id"
      :items="repositoryItems"
      value-key="value"
      icon="i-lucide-folder-git-2"
      placeholder="Choose a repository"
      :aria-label="`Repository: ${repository?.name ?? 'none'}`"
      :search-input="{ placeholder: 'Find a repository' }"
      class="min-w-32 max-w-56 flex-1"
      @update:model-value="openRepository"
    />
    <!-- A single commit is the same in every branch. -->
    <template v-if="repository?.lastSyncedAt && view.view !== 'commit'">
      <template v-if="view.view === 'compare'">
        <RepositoryExplorerRefSelect
          :key="`base ${repository.id}`"
          :model-value="view.base ?? repository.defaultBranch"
          :repository-id="repository.id"
          label="Base"
          @update:model-value="(base) => openComparison(base, view.ref)"
        />
        <UTooltip text="Swap both sides">
          <UButton
            icon="i-lucide-arrow-left-right"
            color="neutral"
            variant="ghost"
            aria-label="Swap both sides"
            @click="
              openComparison(
                view.ref ?? repository.defaultBranch,
                view.base ?? repository.defaultBranch,
              )
            "
          />
        </UTooltip>
      </template>
      <RepositoryExplorerRefSelect
        :key="repository.id"
        :model-value="view.ref ?? repository.defaultBranch"
        :repository-id="repository.id"
        :label="view.view === 'compare' ? 'Compared' : 'Branch or tag'"
        @update:model-value="openRef"
      />
    </template>
    <nav
      v-if="tabs.length > 0"
      aria-label="Views of the repository"
      class="flex flex-wrap gap-1 @3xl/explorer:ms-auto"
    >
      <UButton
        v-for="{ label, icon, to, isCurrent } in tabs"
        :key="label"
        :label="label"
        :icon="icon"
        :to="to"
        :active="isCurrent"
        :aria-current="isCurrent ? 'page' : undefined"
        color="neutral"
        variant="ghost"
        active-variant="soft"
      />
    </nav>
  </div>
</template>
