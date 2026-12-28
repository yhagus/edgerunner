<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'

/** One Target Environment in the list of its Project. */
const props = defineProps<{ environment: TargetEnvironment }>()
const emit = defineEmits<{ edit: []; delete: [] }>()

const { can } = useProjectPermissions()
const headingId = useId()

const path = computed(
  () => `/projects/${props.environment.projectId}/environments/${props.environment.id}`,
)

const actions = computed(() => {
  const items: DropdownMenuItem[] = []
  if (can('target_environments:update')) {
    items.push({ label: 'Edit', icon: 'i-lucide-pencil', onSelect: () => emit('edit') })
  }
  if (can('target_environments:delete')) {
    items.push({
      label: 'Delete',
      icon: 'i-lucide-trash-2',
      color: 'error',
      onSelect: () => emit('delete'),
    })
  }
  return items
})
</script>

<template>
  <li :aria-labelledby="headingId" class="space-y-3 p-4">
    <div class="flex items-start justify-between gap-4">
      <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
        <h2 :id="headingId">
          <ULink :to="path" class="font-medium wrap-anywhere text-highlighted hover:underline">
            {{ environment.name }}
          </ULink>
        </h2>
        <UBadge v-if="environment.isDefault" label="Default" color="neutral" variant="subtle" />
      </div>
      <div class="flex shrink-0 items-center gap-1">
        <UButton
          :to="path"
          label="Branches, secrets and auth states"
          :aria-label="`Branches, secrets and auth states of ${environment.name}`"
          color="neutral"
          variant="outline"
        />
        <UDropdownMenu v-if="actions.length > 0" :items="actions" :content="{ align: 'end' }">
          <UButton
            icon="i-lucide-ellipsis"
            color="neutral"
            variant="ghost"
            :aria-label="`Actions for ${environment.name}`"
          />
        </UDropdownMenu>
      </div>
    </div>
    <TargetEnvironmentUrls :environment="environment" />
  </li>
</template>
