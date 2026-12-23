<script setup lang="ts">
import type { ParameterDraft } from '~/utils/catalog-server'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'

/** Sets the caller's parameter values for an MCP Catalog entry. */
const props = defineProps<{
  server?: Schemas['CatalogServerView']
  /** Starts with the server switched on, for a user who tried to do that. */
  switchOn?: boolean
}>()
const open = defineModel<boolean>('open', { required: true })

const api = useApi()
const toast = useToast()

const draft = reactive({ enabled: false, parameters: [] as ParameterDraft[] })
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

/** Nobody can opt in to a disabled entry, but everyone can leave it. */
const maySwitch = computed(() => props.server?.available || props.server?.enabled)

// Also runs on closing, so that no secret stays in memory.
watch(open, () => {
  failure.value = undefined
  draft.enabled = props.switchOn || (props.server?.enabled ?? false)
  draft.parameters = (props.server?.parameters ?? []).map((parameter) => ({
    parameter,
    text: parameter.value,
    deletesSaved: false,
  }))
})

function placeholderFor({ parameter, deletesSaved }: ParameterDraft): string {
  if (hasHiddenValue(parameter) && !deletesSaved) return 'Type to replace the saved value'
  return parameter.defaultValue ? `Default: ${parameter.defaultValue}` : ''
}

async function handleSubmit() {
  if (!props.server) return
  const { id, name } = props.server
  failure.value = undefined
  saving.value = true
  try {
    const body = { enabled: draft.enabled, parameters: catalogValueChanges(draft.parameters) }
    const params = { path: { id } }
    await unwrap(api.PATCH('/api/v1/agent-profile/catalog-servers/{id}', { params, body }))
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error, mcpServerErrors)
    return
  } finally {
    saving.value = false
  }
  toast.add({ title: `Saved ${name}`, color: 'success' })
  open.value = false
  await reloadAgentProfile()
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="`Set up ${server?.name}`"
    :description="server?.description || 'Your values for this server.'"
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="catalog-server-form"
        ref="form"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <USwitch
          v-model="draft.enabled"
          label="In use"
          :disabled="!maySwitch"
          :description="
            maySwitch
              ? 'The agent starts this server when you send a prompt.'
              : 'An administrator disabled this entry, so nobody can switch it on.'
          "
        />
        <UFormField
          v-for="(item, index) in draft.parameters"
          :key="item.parameter.name"
          :label="item.parameter.name"
          :name="`parameters.${index}`"
          :required="item.parameter.required"
          :help="item.parameter.description"
          :ui="{ label: 'font-mono text-xs' }"
        >
          <template v-if="hasHiddenValue(item.parameter)" #hint>
            <span class="flex items-center gap-1">
              <UIcon name="i-lucide-lock" aria-hidden="true" />
              {{ item.deletesSaved ? 'Deleted when you save' : 'Value saved' }}
            </span>
          </template>
          <UInput
            v-model="item.text"
            :type="item.parameter.secret ? 'password' : 'text'"
            :placeholder="placeholderFor(item)"
            :autocomplete="item.parameter.secret ? 'new-password' : 'off'"
            class="w-full"
          />
          <UButton
            v-if="hasHiddenValue(item.parameter) && item.text === ''"
            :label="item.deletesSaved ? 'Keep the saved value' : 'Delete the saved value'"
            color="neutral"
            variant="link"
            size="xs"
            class="mt-1 px-0"
            @click="item.deletesSaved = !item.deletesSaved"
          />
        </UFormField>
        <!-- Shows errors about the list. Around the list it would give all inputs one ID. -->
        <UFormField name="parameters" />
      </UForm>
    </template>
    <template #footer>
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton type="submit" form="catalog-server-form" label="Save" :loading="saving" />
    </template>
  </USlideover>
</template>
