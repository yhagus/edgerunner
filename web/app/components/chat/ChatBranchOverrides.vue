<script setup lang="ts">
/**
 * Shows which branch of each Tracked Repository the agent reads, and overrides
 * them for one Chat Thread. Key it by environment.
 */
const props = defineProps<{ environmentId: string }>()
/** Refs by the ID of their Tracked Repository. */
const overrides = defineModel<BranchOverrides>({ required: true })

const project = useProject()
const { can } = useProjectPermissions()
const open = ref(false)

const branches = useBranchMappings(props.environmentId)

// A sync may have finished since.
watch(open, (isOpen) => isOpen && branches.refresh())

const overrideCount = computed(
  () => Object.keys(overridesOf(branches.mappings.value ?? [], overrides.value)).length,
)
const label = computed(() => {
  if (overrideCount.value === 0) return 'Branches'
  return overrideCount.value === 1 ? '1 override' : `${overrideCount.value} overrides`
})

function noteOf({ repositoryId, branch, status }: BranchMapping): string {
  if (overrides.value[repositoryId]) return `Instead of ${branch || 'the default branch'}`
  if (status === 'not_synced') return 'Not synced yet'
  if (status === 'missing') return 'The mapped branch is missing. Choose another one.'
  return 'Environment default'
}
</script>

<template>
  <UModal
    v-model:open="open"
    title="Branches for this Chat Thread"
    description="Changes apply only to this chat, starting with your next message."
    :ui="{ footer: 'justify-end' }"
  >
    <UButton
      icon="i-lucide-git-branch"
      title="Choose repository branches for this chat"
      :color="overrideCount > 0 ? 'primary' : 'neutral'"
      :variant="overrideCount > 0 ? 'soft' : 'ghost'"
      class="w-full"
      trailing-icon="i-lucide-chevron-right"
      :ui="{ trailingIcon: 'ms-auto' }"
    >
      <span>Branches</span>
      <span v-if="overrideCount">{{ label }}</span>
    </UButton>
    <template #body>
      <BranchMappingOverrides
        v-model="overrides"
        :branches="branches"
        noun="Branch"
        label="Tracked Repositories"
        empty-text="This Project has no Tracked Repository, so the agent has no code to read."
      >
        <template #note="{ mapping }">{{ noteOf(mapping) }}</template>
      </BranchMappingOverrides>
    </template>
    <template #footer>
      <UButton
        v-if="can('target_environments:update')"
        :to="`/projects/${project.id}/environments/${environmentId}`"
        target="_blank"
        label="Edit environment defaults"
        trailing-icon="i-lucide-external-link"
        variant="link"
        class="me-auto"
        @click="open = false"
      />
      <UButton label="Done" @click="open = false" />
    </template>
  </UModal>
</template>
