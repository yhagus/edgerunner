<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { describeError, formErrors } from '~/api/api-error'

/** Sets the failure webhook of a Scheduled Run, or replaces the one it has. */
const props = defineProps<{ schedule?: ScheduledRun }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()

/** The API's limit, see api/project/v1/scheduled_run.proto. */
const urlLength = 2048

const schema = v.object({
  kind: v.picklist(['slack', 'discord', 'generic']),
  url: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter the URL'),
    v.maxLength(urlLength, `Use at most ${urlLength} characters`),
  ),
  headers: v.array(secretHeaderSchema),
})
type WebhookInput = v.InferOutput<typeof schema>

const kindItems = Object.entries(webhookKinds).map(([value, { label, description }]) => ({
  value,
  label,
  description,
}))

const toast = useToast()
const { replaceWebhook } = useScheduledRuns()

const draft = reactive({
  kind: 'slack' as WebhookKind,
  url: '',
  headers: [] as EditableHeader[],
})
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

const savedWebhook = computed(() => props.schedule?.webhook)

// Also runs on closing, so that no secret stays in memory.
watch(open, () => {
  failure.value = undefined
  const kind = savedWebhook.value?.kind
  Object.assign(draft, {
    kind: isWebhookKind(kind) ? kind : 'slack',
    url: '',
    headers: emptyHeaders(savedWebhook.value?.headerNames ?? []),
  })
})

async function handleSubmit({ data }: FormSubmitEvent<WebhookInput>) {
  if (!props.schedule) return
  failure.value = undefined
  saving.value = true
  try {
    await replaceWebhook(props.schedule.id, data)
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error)
    return
  } finally {
    saving.value = false
  }
  toast.add({ title: `Saved the webhook of ${props.schedule.name}`, color: 'success' })
  open.value = false
  emit('saved')
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="savedWebhook ? 'Replace failure webhook' : 'Add failure webhook'"
    :description="`Tells your team when a Test Run of ${schedule?.name} fails, times out or could not finish. A time without a Test Run is not reported.`"
    :ui="{ content: 'sm:max-w-xl', footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="webhook-form"
        ref="form"
        :schema="schema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UAlert
          v-if="savedWebhook"
          color="warning"
          variant="subtle"
          icon="i-lucide-triangle-alert"
          :ui="{ title: 'text-highlighted', description: 'text-default' }"
          title="This replaces the whole saved webhook"
          description="Nobody can see its URL and header values again, so enter all of them, including those that did not change."
        />
        <UFormField name="kind">
          <URadioGroup v-model="draft.kind" legend="Receiver" :items="kindItems" />
        </UFormField>
        <UFormField
          label="URL"
          name="url"
          description="It is encrypted when you save, and nobody can see it again."
          help="Starts with https, or http for a private address or internal name."
        >
          <UInput
            v-model="draft.url"
            autocomplete="off"
            spellcheck="false"
            inputmode="url"
            :placeholder="webhookKinds[draft.kind].placeholder"
            class="w-full"
            :ui="{ base: 'font-mono' }"
          />
        </UFormField>
        <section aria-labelledby="webhook-headers-heading" class="space-y-3">
          <div>
            <h3 id="webhook-headers-heading" class="font-medium text-highlighted">Headers</h3>
            <p class="text-sm text-muted">
              Only if the receiver asks for them, such as an access token. Values are stored
              encrypted and never shown again.
            </p>
          </div>
          <SecretHeaderFields v-model="draft.headers" />
          <!-- Shows errors about the list. Around the list it would give all inputs one ID. -->
          <UFormField name="headers" />
        </section>
      </UForm>
    </template>
    <template #footer>
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton type="submit" form="webhook-form" label="Save webhook" :loading="saving" />
    </template>
  </USlideover>
</template>
