<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'
import type { Schemas } from '~/api/api-client'

/** One member in the list of the open Project. */
const props = defineProps<{ member: Schemas['ProjectMemberView'] }>()
const emit = defineEmits<{ remove: [] }>()

const project = useProject()
const { profile } = useSession()

const actions = computed<DropdownMenuItem[]>(() => {
  if (props.member.owner || !mayShareProject(project.value)) return []
  return [
    {
      label: 'Remove from Project',
      icon: 'i-lucide-user-minus',
      color: 'error',
      onSelect: () => emit('remove'),
    },
  ]
})
</script>

<template>
  <li class="flex items-center justify-between gap-4 p-4">
    <div class="min-w-0">
      <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
        <p class="font-medium wrap-anywhere text-highlighted">
          {{ member.user.name }}
          <span v-if="member.user.id === profile?.id" class="font-normal text-muted">(you)</span>
        </p>
        <UBadge v-if="member.owner" label="Owner" color="primary" variant="subtle" />
      </div>
      <p v-if="member.email" class="text-sm wrap-anywhere text-muted">{{ member.email }}</p>
    </div>
    <UDropdownMenu v-if="actions.length > 0" :items="actions" :content="{ align: 'end' }">
      <UButton
        icon="i-lucide-ellipsis"
        color="neutral"
        variant="ghost"
        :aria-label="`Actions for ${member.user.name}`"
      />
    </UDropdownMenu>
  </li>
</template>
