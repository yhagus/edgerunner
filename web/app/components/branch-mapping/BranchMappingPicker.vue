<script setup lang="ts">
import { refDebounced } from '@vueuse/core'
import { unwrap } from '~/api/api-client'
import { describeError } from '~/api/api-error'

/**
 * Chooses the branch of one Tracked Repository. It offers the synced branches
 * and takes any other name too, because a branch may be synced later.
 */
const props = defineProps<{ projectId: string; mapping: BranchMapping; saving: boolean }>()
const emit = defineEmits<{ choose: [branch: string]; followDefault: [] }>()

/** Stands for no mapping. Git allows no spaces in a branch name, so none can equal it. */
const defaultBranchValue = 'default branch'
const searchDelayMilliseconds = 250

const api = useApi()
const open = ref(false)
const searchTerm = ref('')
const search = refDebounced(searchTerm, searchDelayMilliseconds)

const { data, error, status, execute } = useAsyncData(
  `branches-${props.mapping.repositoryId}`,
  async () => {
    const searched = search.value
    const { items, truncated } = await unwrap(
      api.GET('/api/v1/projects/{projectId}/tracked-repositories/{id}/branches', {
        params: {
          path: { projectId: props.projectId, id: props.mapping.repositoryId },
          query: { search: searched },
        },
      }),
    )
    return { searched, truncated, names: items.map(({ name }) => name) }
  },
  { immediate: false },
)
watch([open, search], ([isOpen]) => {
  if (isOpen) void execute()
})

/** The default branch has no name before the first sync. */
const currentLabel = computed(() => props.mapping.branch || 'Default branch')

const items = computed(() => {
  const branches = (data.value?.names ?? []).map((name) => ({
    value: name,
    label: name,
    icon: 'i-lucide-git-branch',
  }))
  if (searchTerm.value) return branches
  const followDefault = {
    value: defaultBranchValue,
    label: 'Follow the default branch',
    icon: 'i-lucide-corner-down-right',
  }
  return [followDefault, ...branches]
})

/** Offers the typed name only once it is known not to be a synced branch. */
const offersTypedName = computed(
  () => Boolean(error.value) || data.value?.searched === searchTerm.value,
)

const note = computed(() => {
  if (status.value === 'pending') return 'Loading branches…'
  if (error.value) {
    return `${describeError(error.value, {
      TRACKED_REPOSITORY_NOT_SYNCED: 'This repository has no synced branches yet.',
    })} You can type a branch name.`
  }
  return data.value?.truncated ? 'There are more branches. Search to find them.' : undefined
})

function handleSelect(value: string) {
  if (value === defaultBranchValue) emit('followDefault')
  else emit('choose', value)
}

function handleTypedName(name: string) {
  open.value = false
  searchTerm.value = ''
  emit('choose', name)
}
</script>

<template>
  <USelectMenu
    v-model:open="open"
    v-model:search-term="searchTerm"
    :model-value="isMapped(mapping) ? mapping.branch : defaultBranchValue"
    :items="items"
    value-key="value"
    ignore-filter
    virtualize
    :create-item="offersTypedName ? { when: 'always', position: 'bottom' } : false"
    :search-input="{ placeholder: 'Search branches', icon: 'i-lucide-search' }"
    :loading="saving"
    icon="i-lucide-git-branch"
    :aria-label="`Branch of ${mapping.repositoryName}: ${currentLabel}`"
    :ui="{ content: 'min-w-72', itemLabel: 'font-mono text-xs' }"
    @update:model-value="handleSelect"
    @create="handleTypedName"
  >
    <span class="truncate font-mono text-xs">{{ currentLabel }}</span>
    <template #create-item-label="{ item }">
      Use “{{ item }}”{{ error ? '' : ', which is not synced' }}
    </template>
    <template #empty>No synced branch has this name.</template>
    <template v-if="note" #content-bottom>
      <p role="status" class="border-t border-default p-2 text-xs text-muted">{{ note }}</p>
    </template>
  </USelectMenu>
</template>
