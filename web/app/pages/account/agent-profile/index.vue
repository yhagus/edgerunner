<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'

definePageMeta({
  permission: 'agent_profiles:read',
  navigation: {
    section: 'account',
    label: 'Agent settings',
    icon: 'i-lucide-bot',
    order: 30,
  },
})

const props = defineProps<{ profile: Schemas['AgentProfileView'] }>()

/** The API's limit, see api/agentprofile/v1/agent_profile.proto. */
const maxInstructionsBytes = 16_384

const api = useApi()
const toast = useToast()
const { can } = usePermissions()
const mayEdit = can('agent_profiles:update')

const instructions = ref(props.profile.instructions)
const savedInstructions = ref(props.profile.instructions)
const hasChanges = computed(() => instructions.value !== savedInstructions.value)
const saving = ref(false)
const failure = ref<string>()

async function handleSave() {
  if (saving.value || !hasChanges.value) return
  saving.value = true
  failure.value = undefined
  const body = { instructions: instructions.value }
  try {
    await unwrap(api.PATCH('/api/v1/agent-profile', { body }))
    savedInstructions.value = body.instructions
    toast.add({ title: 'Saved your instructions', color: 'success' })
  } catch (error) {
    failure.value = formErrors(error)[0]?.message ?? describeError(error)
    return
  } finally {
    saving.value = false
  }
  await reloadAgentProfile()
}

defineShortcuts({ meta_s: { usingInput: true, handler: handleSave } })
</script>

<template>
  <div class="flex flex-1 flex-col gap-4">
    <div class="flex items-end justify-between gap-4">
      <p class="max-w-prose text-sm text-muted">
        Added to the agent's instructions in every prompt you send. Only you see and use them.
      </p>
      <UButton
        v-if="mayEdit"
        class="shrink-0"
        label="Save"
        :disabled="!hasChanges"
        :loading="saving"
        @click="handleSave"
      />
    </div>
    <MarkdownEditor
      v-model="instructions"
      label="Extra instructions"
      placeholder="For example: Prefer role-based locators. Always check the empty and error states."
      :max-bytes="maxInstructionsBytes"
      :error="failure"
      :readonly="!mayEdit"
    >
      <template #help>Markdown. {{ hasChanges ? 'You have unsaved changes.' : '' }}</template>
    </MarkdownEditor>
    <UnsavedChangesGuard :has-changes="hasChanges" />
  </div>
</template>
