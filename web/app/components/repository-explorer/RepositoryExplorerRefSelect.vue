<script setup lang="ts">
import type { SelectMenuItem } from '@nuxt/ui'
import { refDebounced } from '@vueuse/core'
import { describeError } from '~/api/api-error'

/** Chooses a branch or tag. Loads them when it opens for the first time. */
const props = defineProps<{ repositoryId: string; label: string }>()
/** Can also be a commit SHA, from a link. */
const selected = defineModel<string>({ required: true })

const { listBranches, listTags } = useRepositoryExplorer(props.repositoryId)

const searchDelayMilliseconds = 250

const opened = ref(false)
const searchTerm = ref('')
const search = refDebounced(searchTerm, searchDelayMilliseconds)

const { data, error, status, execute } = useAsyncData(
  `explorer-refs-${useId()}`,
  async () => {
    // The API answers with a limited number, so a long list needs its search.
    const [branches, tags] = await Promise.all([listBranches(search.value), listTags(search.value)])
    return { branches, tags, search: search.value }
  },
  { immediate: false },
)

const emptyText = computed(() => {
  if (error.value) return describeError(error.value)
  return status.value === 'pending' ? 'Loading branches and tags…' : 'No branch or tag matches'
})

const isIncomplete = computed(() =>
  Boolean(data.value?.branches.truncated || data.value?.tags.truncated),
)

watch(opened, (isOpen) => {
  if (isOpen) void execute()
})
watch(search, () => {
  // The menu filters a complete list by itself, without asking the API again.
  const isComplete = data.value?.search === '' && !isIncomplete.value
  if (opened.value && !isComplete) void execute()
})

const items = computed((): SelectMenuItem[][] => {
  if (!data.value) return []
  const { branches, tags } = data.value
  const branchNames = new Set(branches.items.map(({ name }) => name))
  const groups = [
    [
      { type: 'label' as const, label: 'Branches' },
      ...branches.items.map(({ name, isDefault }) => ({
        label: name,
        value: name,
        icon: 'i-lucide-git-branch',
        description: isDefault ? 'Default branch' : undefined,
      })),
    ],
    [
      { type: 'label' as const, label: 'Tags' },
      ...tags.items.map(({ name, fullName }) => ({
        label: name,
        // The short name of both means the branch.
        value: branchNames.has(name) ? fullName : name,
        icon: 'i-lucide-tag',
      })),
    ],
  ]
  return groups.filter((group) => group.length > 1)
})

const icon = computed(() => {
  if (isCommitSha(selected.value)) return 'i-lucide-git-commit-horizontal'
  const isTag =
    selected.value.startsWith('refs/tags/') ||
    data.value?.tags.items.some(({ name }) => name === selected.value)
  return isTag ? 'i-lucide-tag' : 'i-lucide-git-branch'
})
</script>

<template>
  <USelectMenu
    v-model="selected"
    v-model:open="opened"
    v-model:search-term="searchTerm"
    :aria-label="`${label}: ${refLabel(selected)}`"
    :items="items"
    value-key="value"
    :icon="icon"
    :loading="status === 'pending'"
    :search-input="{ placeholder: 'Find a branch or tag' }"
    virtualize
    class="w-56 max-w-full"
    :ui="{ content: 'w-80 max-w-[calc(100vw-1rem)]' }"
  >
    <span class="truncate">{{ refLabel(selected) }}</span>
    <template #empty>{{ emptyText }}</template>
    <template v-if="isIncomplete" #content-bottom>
      <p class="border-t border-default px-3 py-2 text-xs text-muted">
        Not all are listed. Type more of the name to find the rest.
      </p>
    </template>
  </USelectMenu>
</template>
