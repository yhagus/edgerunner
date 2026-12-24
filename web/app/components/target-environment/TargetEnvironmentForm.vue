<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'

/** Creates a Target Environment, or edits `environment` when there is one. */
const props = defineProps<{ projectId: string; environment?: TargetEnvironment }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()

/** The API's limit, see api/project/v1/target_environment.proto. */
const baseUrlLength = 2048

// The API decides which addresses a test may call and words the refusal.
const baseUrlSchema = v.pipe(
  v.string(),
  v.trim(),
  v.regex(/^https?:\/\//i, 'Start with https:// or http://'),
  v.maxLength(baseUrlLength, `Use at most ${baseUrlLength} characters`),
)
const schema = v.object({
  name: nameSchema,
  webBaseUrl: baseUrlSchema,
  apiBaseUrl: baseUrlSchema,
  isDefault: v.boolean(),
})
type EnvironmentInput = v.InferOutput<typeof schema>

const api = useApi()
const toast = useToast()

const draft = reactive<EnvironmentInput>({
  name: '',
  webBaseUrl: '',
  apiBaseUrl: '',
  isDefault: false,
})
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

watch(open, (isOpen) => {
  if (!isOpen) return
  failure.value = undefined
  Object.assign(draft, {
    name: props.environment?.name ?? '',
    webBaseUrl: props.environment?.webBaseUrl ?? '',
    apiBaseUrl: props.environment?.apiBaseUrl ?? '',
    isDefault: props.environment?.isDefault ?? false,
  })
})

async function handleSubmit({ data }: FormSubmitEvent<EnvironmentInput>) {
  failure.value = undefined
  saving.value = true
  try {
    const { name } = await save(data)
    toast.add({ title: props.environment ? `Saved ${name}` : `Created ${name}`, color: 'success' })
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error, {
      TARGET_ENVIRONMENT_NAME_TAKEN: 'Another Target Environment of this Project has this name.',
    })
    return
  } finally {
    saving.value = false
  }
  open.value = false
  emit('saved')
}

function save(body: EnvironmentInput) {
  const { projectId, environment } = props
  if (!environment) {
    const params = { path: { projectId } }
    return unwrap(api.POST('/api/v1/projects/{projectId}/target-environments', { params, body }))
  }
  const params = { path: { projectId, id: environment.id } }
  return unwrap(
    api.PATCH('/api/v1/projects/{projectId}/target-environments/{id}', { params, body }),
  )
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="environment ? `Edit ${environment.name}` : 'Create Target Environment'"
    description="A published deployment of the product that tests run against."
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="target-environment-form"
        ref="form"
        :schema="schema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Name" name="name">
          <UInput v-model="draft.name" autocomplete="off" placeholder="stg" class="w-full" />
        </UFormField>
        <UFormField
          label="Web base URL"
          name="webBaseUrl"
          help="Where the web app is published. Tests open their pages below this address."
        >
          <UInput
            v-model="draft.webBaseUrl"
            autocomplete="off"
            spellcheck="false"
            inputmode="url"
            placeholder="https://stg.example.com"
            class="w-full"
            :ui="{ base: 'font-mono' }"
          />
        </UFormField>
        <UFormField
          label="API base URL"
          name="apiBaseUrl"
          help="Where its API answers. API tests send their requests below this address."
        >
          <UInput
            v-model="draft.apiBaseUrl"
            autocomplete="off"
            spellcheck="false"
            inputmode="url"
            placeholder="https://api.stg.example.com"
            class="w-full"
            :ui="{ base: 'font-mono' }"
          />
        </UFormField>
        <UFormField name="isDefault">
          <USwitch
            v-model="draft.isDefault"
            label="Default"
            description="The Target Environment to use when nobody chooses one. A Project has at most one, so this replaces the current default."
          />
        </UFormField>
      </UForm>
    </template>
    <template #footer>
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton
        type="submit"
        form="target-environment-form"
        :label="environment ? 'Save' : 'Create'"
        :loading="saving"
      />
    </template>
  </USlideover>
</template>
