<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import type { EditableParameter } from './McpCatalogParameters.vue'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'

/** Adds an MCP Catalog entry, or edits `entry` when there is one. */
const props = defineProps<{ entry?: Schemas['McpCatalogEntryView'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()

// The API's limits, see api/mcpcatalog/v1/mcp_catalog.proto.
const commandLength = 64
const descriptionLength = 1000
const parameterNameLength = 64
const parameterDescriptionLength = 500
const defaultValueLength = 2000

function textSchema(maxLength: number) {
  return v.pipe(v.string(), v.maxLength(maxLength, `Use at most ${maxLength} characters`))
}

const parameterSchema = v.object({
  name: v.pipe(
    v.string(),
    v.trim(),
    v.maxLength(parameterNameLength, `Use at most ${parameterNameLength} characters`),
    v.regex(
      /^[A-Z][A-Z0-9]*(_[A-Z0-9]+)*$/,
      'Use capital letters, digits and single underscores, such as API_TOKEN',
    ),
  ),
  description: textSchema(parameterDescriptionLength),
  secret: v.boolean(),
  required: v.boolean(),
  defaultValue: textSchema(defaultValueLength),
})

const schema = v.object({
  name: slugSchema(mcpServerNameLength),
  command: slugSchema(commandLength),
  description: textSchema(descriptionLength),
  enabled: v.boolean(),
  parameters: v.array(parameterSchema),
})
type EntryInput = v.InferOutput<typeof schema>

const api = useApi()
const toast = useToast()

const draft = reactive({
  name: '',
  command: '',
  description: '',
  enabled: true,
  parameters: [] as EditableParameter[],
})
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

watch(open, (isOpen) => {
  if (!isOpen) return
  failure.value = undefined
  Object.assign(draft, {
    name: props.entry?.name ?? '',
    command: props.entry?.command ?? '',
    description: props.entry?.description ?? '',
    enabled: props.entry?.enabled ?? true,
    parameters:
      props.entry?.parameters.map((parameter) => ({ ...parameter, key: crypto.randomUUID() })) ??
      [],
  })
})

async function handleSubmit({ data }: FormSubmitEvent<EntryInput>) {
  failure.value = undefined
  saving.value = true
  try {
    const { name } = await save(data)
    toast.add({ title: props.entry ? `Saved ${name}` : `Added ${name}`, color: 'success' })
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error, mcpServerErrors)
    return
  } finally {
    saving.value = false
  }
  open.value = false
  emit('saved')
}

function save({ name, command, description, enabled, parameters }: EntryInput) {
  if (!props.entry) {
    const body = { name, command, description, enabled, parameters }
    return unwrap(api.POST('/api/v1/mcp-catalog', { body }))
  }
  return unwrap(
    api.PATCH('/api/v1/mcp-catalog/{id}', {
      params: { path: { id: props.entry.id } },
      body: { description, enabled, parameters },
    }),
  )
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="entry ? `Edit ${entry.name}` : 'Add MCP Catalog entry'"
    :description="
      entry
        ? 'Changes apply to everyone who selected this entry, from their next prompt.'
        : 'Users can then enable this server in their Agent Profile.'
    "
    :ui="{ content: 'sm:max-w-xl', footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="mcp-catalog-form"
        ref="form"
        :schema="schema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <p v-if="entry" class="text-sm text-muted">
          Runs <code class="font-mono text-default">{{ entry.command }}</code>. The name and command
          are final, because users gave their values to this server. Add another entry to use a
          different command.
        </p>
        <template v-else>
          <UFormField
            label="Name"
            name="name"
            help="The agent sees it in tool names. It cannot be changed later."
          >
            <UInput
              v-model="draft.name"
              placeholder="issue-tracker"
              autocomplete="off"
              spellcheck="false"
              class="w-full"
            />
          </UFormField>
          <UFormField
            label="Command"
            name="command"
            help="An executable installed in the runner image, without a path or arguments. It cannot be changed later."
          >
            <UInput
              v-model="draft.command"
              placeholder="issue-tracker-mcp"
              autocomplete="off"
              spellcheck="false"
              class="w-full"
              :ui="{ base: 'font-mono' }"
            />
          </UFormField>
        </template>
        <UFormField label="Description" name="description">
          <UTextarea v-model="draft.description" :rows="2" autoresize class="w-full" />
        </UFormField>
        <USwitch
          v-model="draft.enabled"
          label="Enabled"
          description="A disabled entry runs for nobody. Users keep their selections and values."
        />
        <USeparator />
        <McpCatalogParameters v-model="draft.parameters" />
        <!-- Shows errors about the list. Around the list it would give all inputs one ID. -->
        <UFormField name="parameters" />
        <UAlert
          v-if="entry"
          color="neutral"
          variant="subtle"
          icon="i-lucide-info"
          title="Changing parameters affects existing selections"
          description="Values of a removed or renamed parameter are no longer used. A new required parameter without a default value stops the server for each user until they fill it in."
        />
      </UForm>
    </template>
    <template #footer>
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton
        type="submit"
        form="mcp-catalog-form"
        :label="entry ? 'Save' : 'Add entry'"
        :loading="saving"
      />
    </template>
  </USlideover>
</template>
