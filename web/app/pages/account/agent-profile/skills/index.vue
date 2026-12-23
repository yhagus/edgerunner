<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'
import type { Schemas } from '~/api/api-client'

type Skill = Schemas['SkillSummary']

defineProps<{ profile: Schemas['AgentProfileView'] }>()

const api = useApi()
const toast = useToast()
const { can } = usePermissions()
const mayEdit = can('agent_profiles:update')

const wideOnly = { class: { th: 'hidden md:table-cell', td: 'hidden md:table-cell' } }
const columns: TableColumn<Skill>[] = [
  { accessorKey: 'name', header: 'Name', meta: { class: { td: 'w-full whitespace-normal' } } },
  { accessorKey: 'updatedAt', header: 'Changed', meta: wideOnly },
  { accessorKey: 'enabled', header: 'In use' },
  { id: 'actions', header: () => h('span', { class: 'sr-only' }, 'Actions') },
]

const { togglingId, toggle } = useEnabledToggle((id, enabled) =>
  api.PATCH('/api/v1/agent-profile/skills/{id}', { params: { path: { id } }, body: { enabled } }),
)

const deletionOpen = ref(false)
const deletedSkill = ref<Skill>()

function handleDelete(skill: Skill) {
  deletedSkill.value = skill
  deletionOpen.value = true
}

async function deleteSkill() {
  if (!deletedSkill.value) return
  const { id, name } = deletedSkill.value
  await api.DELETE('/api/v1/agent-profile/skills/{id}', { params: { path: { id } } })
  await reloadAgentProfile()
  toast.add({ title: `Deleted ${name}`, color: 'success' })
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex items-end justify-between gap-4">
      <p class="max-w-prose text-sm text-muted">
        Instructions for one kind of task, which the agent reads when a prompt calls for them.
      </p>
      <UButton
        v-if="mayEdit"
        class="shrink-0"
        to="/account/agent-profile/skills/new"
        label="Create Skill"
        icon="i-lucide-plus"
      />
    </div>

    <UTable
      :data="profile.skills"
      :columns="columns"
      :get-row-id="(skill) => skill.id"
      caption="Your Skills"
      class="rounded-md border border-default"
    >
      <template #empty>
        <UEmpty
          variant="naked"
          icon="i-lucide-sparkles"
          title="You have no Skills yet"
          description="Write down how you test something once, and the agent follows it every time."
        />
      </template>
      <template #name-cell="{ row: { original: skill } }">
        <ULink
          :to="`/account/agent-profile/skills/${skill.id}`"
          class="font-medium break-words text-highlighted hover:underline"
        >
          {{ skill.name }}
        </ULink>
      </template>
      <template #updatedAt-cell="{ row: { original: skill } }">
        <NuxtTime :datetime="skill.updatedAt" relative numeric="auto" title />
      </template>
      <template #enabled-cell="{ row: { original: skill } }">
        <USwitch
          :model-value="skill.enabled"
          :disabled="!mayEdit"
          :loading="togglingId === skill.id"
          :aria-label="`Use ${skill.name}`"
          @update:model-value="toggle(skill)"
        />
      </template>
      <template #actions-cell="{ row: { original: skill } }">
        <div v-if="mayEdit" class="flex justify-end">
          <UButton
            icon="i-lucide-trash-2"
            color="neutral"
            variant="ghost"
            :aria-label="`Delete ${skill.name}`"
            @click="handleDelete(skill)"
          />
        </div>
      </template>
    </UTable>

    <ConfirmModal
      v-model:open="deletionOpen"
      :title="`Delete ${deletedSkill?.name}?`"
      description="Its text is lost. Switch the Skill off instead to keep it."
      confirm-label="Delete"
      :action="deleteSkill"
    />
  </div>
</template>
