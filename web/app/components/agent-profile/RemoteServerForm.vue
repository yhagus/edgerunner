<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import type { EditableHeader } from './RemoteHeaders.vue'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'

/** Adds a Remote MCP server, or edits `server` when there is one. */
const props = defineProps<{ server?: Schemas['RemoteMcpServerView'] }>()
const open = defineModel<boolean>('open', { required: true })

// The API's limits, see api/agentprofile/v1/agent_profile.proto.
const urlLength = 2048
const headerNameLength = 100
const headerValueLength = 8192

const headerSchema = v.object({
  name: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter a name'),
    v.maxLength(headerNameLength, `Use at most ${headerNameLength} characters`),
    v.regex(/^[A-Za-z0-9!#$%&'*+.^_`|~-]+$/, 'Use letters, digits and hyphens'),
  ),
  value: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter a value'),
    v.maxLength(headerValueLength, `Use at most ${headerValueLength} characters`),
    v.regex(/^[ -~]+$/, 'Use letters, digits and symbols of a US keyboard'),
  ),
})

const schema = v.object({
  name: slugSchema(mcpServerNameLength),
  transport: v.picklist(['http', 'sse']),
  url: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter the URL'),
    v.maxLength(urlLength, `Use at most ${urlLength} characters`),
  ),
  enabled: v.boolean(),
  /** Left out to keep the saved headers. */
  headers: v.optional(v.array(headerSchema)),
})
type ServerInput = v.InferOutput<typeof schema>

const transports = [
  { value: 'http', label: 'Streamable HTTP', description: 'What current servers use' },
  { value: 'sse', label: 'SSE', description: 'Only for older servers' },
]

// The theme's yellow text is hard to read on the light background.
const warningText = { title: 'text-highlighted', description: 'text-default' }

const api = useApi()
const toast = useToast()

const draft = reactive({
  name: '',
  transport: 'http' as ServerInput['transport'],
  url: '',
  enabled: true,
  headers: [] as EditableHeader[],
})
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

const wantsNewHeaders = ref(false)
const savedHeaderNames = computed(() => props.server?.headerNames ?? [])
const isUrlChanged = computed(
  () => props.server !== undefined && draft.url.trim() !== props.server.url,
)
// The API never sends saved headers to a URL they were not entered for.
const keepsSavedHeaders = computed(
  () => savedHeaderNames.value.length > 0 && !isUrlChanged.value && !wantsNewHeaders.value,
)
const validatedState = computed(() => ({
  ...draft,
  headers: keepsSavedHeaders.value ? undefined : draft.headers,
}))

// Also runs on closing, so that no header value stays in memory.
watch(open, () => {
  failure.value = undefined
  wantsNewHeaders.value = false
  Object.assign(draft, {
    name: props.server?.name ?? '',
    transport: props.server?.transport ?? 'http',
    url: props.server?.url ?? '',
    enabled: props.server?.enabled ?? true,
    headers: savedHeaderNames.value.map((name) => ({ key: crypto.randomUUID(), name, value: '' })),
  })
})

async function handleSubmit({ data }: FormSubmitEvent<ServerInput>) {
  failure.value = undefined
  saving.value = true
  try {
    await save(data)
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error, mcpServerErrors)
    return
  } finally {
    saving.value = false
  }
  toast.add({ title: `Saved ${data.name}`, color: 'success' })
  open.value = false
  await reloadAgentProfile()
}

function save(body: ServerInput) {
  if (!props.server) return unwrap(api.POST('/api/v1/agent-profile/remote-mcp-servers', { body }))
  const params = { path: { id: props.server.id } }
  return unwrap(api.PATCH('/api/v1/agent-profile/remote-mcp-servers/{id}', { params, body }))
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="server ? `Edit ${server.name}` : 'Add Remote MCP server'"
    description="The agent connects to it whenever you send a prompt."
    :ui="{ content: 'sm:max-w-xl', footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="remote-server-form"
        ref="form"
        :schema="schema"
        :state="validatedState"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Name" name="name" help="The agent sees it in tool names.">
          <UInput
            v-model="draft.name"
            placeholder="issue-tracker"
            autocomplete="off"
            spellcheck="false"
            class="w-full"
          />
        </UFormField>
        <UFormField name="transport">
          <URadioGroup v-model="draft.transport" legend="Transport" :items="transports" />
        </UFormField>
        <UFormField
          label="URL"
          name="url"
          help="Starts with https, or http for a private address or internal name. Put secrets in headers, because the URL stays readable."
        >
          <UInput
            v-model="draft.url"
            type="url"
            placeholder="https://mcp.example.com/mcp"
            autocomplete="off"
            class="w-full"
          />
        </UFormField>

        <section aria-labelledby="headers-heading" class="space-y-3">
          <div>
            <h3 id="headers-heading" class="font-medium text-highlighted">Headers</h3>
            <p class="text-sm text-muted">Values are stored encrypted and never shown again.</p>
          </div>
          <template v-if="keepsSavedHeaders">
            <ul class="divide-y divide-default rounded-md border border-default">
              <li
                v-for="name in savedHeaderNames"
                :key="name"
                class="flex items-center justify-between gap-3 px-3 py-2"
              >
                <code class="min-w-0 font-mono text-xs break-all">{{ name }}</code>
                <UBadge
                  icon="i-lucide-lock"
                  label="Value saved"
                  color="neutral"
                  variant="subtle"
                  class="shrink-0"
                />
              </li>
            </ul>
            <UButton
              label="Replace headers"
              color="neutral"
              variant="outline"
              @click="wantsNewHeaders = true"
            />
          </template>
          <template v-else>
            <UAlert
              v-if="savedHeaderNames.length > 0 && isUrlChanged"
              color="warning"
              variant="subtle"
              :ui="warningText"
              icon="i-lucide-triangle-alert"
              title="Enter the headers again"
              description="Saved values are not sent to a URL they were not entered for. Remove the headers that the new URL does not need."
            />
            <UAlert
              v-else-if="savedHeaderNames.length > 0"
              color="warning"
              variant="subtle"
              :ui="warningText"
              icon="i-lucide-triangle-alert"
              title="These headers replace all saved ones"
              description="Enter the value of every header you want to keep, including those that did not change."
              :actions="[
                {
                  label: 'Keep the saved headers',
                  color: 'neutral',
                  variant: 'outline',
                  onClick: () => (wantsNewHeaders = false),
                },
              ]"
            />
            <AgentProfileRemoteHeaders v-model="draft.headers" />
          </template>
          <!-- Shows errors about the list. Around the list it would give all inputs one ID. -->
          <UFormField name="headers" />
        </section>

        <USwitch
          v-model="draft.enabled"
          label="In use"
          description="Switch it off to keep the server without connecting to it."
        />
      </UForm>
    </template>
    <template #footer>
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton
        type="submit"
        form="remote-server-form"
        :label="server ? 'Save' : 'Add server'"
        :loading="saving"
      />
    </template>
  </USlideover>
</template>
