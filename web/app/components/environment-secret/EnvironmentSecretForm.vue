<script setup lang="ts">
import type { FormSubmitEvent } from '@nuxt/ui'
import { describeError, formErrors } from '~/api/api-error'

/** Adds an Environment Secret, or replaces the value of `secret` when there is one. */
const props = defineProps<{ environment: TargetEnvironment; secret?: EnvironmentSecret }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()

const api = useApi()
const toast = useToast()

const draft = reactive<EnvironmentSecretInput>({ key: '', value: '' })
const hasSeveralLines = ref(false)
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

const schema = computed(() => (props.secret ? secretRotationSchema : newSecretSchema))

watch(open, (isOpen) => {
  // Also on closing, so that the page does not hold on to a secret.
  draft.value = ''
  if (!isOpen) return
  failure.value = undefined
  hasSeveralLines.value = false
  draft.key = props.secret?.key ?? ''
})

function handleLinesChange() {
  // A one-line field drops the line breaks of what is pasted into it, so its
  // text is not the value that the user meant.
  draft.value = ''
}

async function handleSubmit({ data }: FormSubmitEvent<EnvironmentSecretInput>) {
  failure.value = undefined
  saving.value = true
  try {
    await save(data)
    toast.add({
      title: props.secret ? `Rotated ${data.key}` : `Added ${data.key}`,
      color: 'success',
    })
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error, {
      ENVIRONMENT_SECRET_KEY_TAKEN:
        'This Target Environment already has a secret with this key name. Rotate that one to change its value.',
    })
    return
  } finally {
    saving.value = false
  }
  open.value = false
  emit('saved')
}

function save({ key, value }: EnvironmentSecretInput) {
  const { projectId, id: environmentId } = props.environment
  if (!props.secret) {
    return api.POST('/api/v1/projects/{projectId}/target-environments/{environmentId}/secrets', {
      params: { path: { projectId, environmentId } },
      body: { key, value },
    })
  }
  return api.PATCH(
    '/api/v1/projects/{projectId}/target-environments/{environmentId}/secrets/{key}',
    { params: { path: { projectId, environmentId, key } }, body: { value } },
  )
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="secret ? `Rotate ${secret.key}` : 'Add Environment Secret'"
    :description="
      secret
        ? `The new value takes the place of the current one in ${environment.name}. The current one cannot be shown.`
        : `Tests against ${environment.name} read it as an environment variable. The agent only sees its key name.`
    "
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="environment-secret-form"
        ref="form"
        :schema="schema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <div v-if="!secret" class="space-y-1">
          <UFormField
            label="Key name"
            name="key"
            help="The agent sees this name, so keep anything secret out of it. It cannot be changed later."
          >
            <UInput
              v-model="draft.key"
              autocomplete="off"
              autocapitalize="characters"
              spellcheck="false"
              placeholder="QA_PASSWORD"
              class="w-full"
              :ui="{ base: 'font-mono' }"
            />
          </UFormField>
          <EnvironmentSecretReservedKeys />
        </div>
        <UFormField
          label="Value"
          name="value"
          description="It is encrypted when you save, and nobody can see it again."
        >
          <UTextarea
            v-if="hasSeveralLines"
            v-model="draft.value"
            :rows="8"
            autocomplete="off"
            spellcheck="false"
            class="w-full"
            :ui="{ base: 'font-mono text-xs' }"
          />
          <UInput
            v-else
            v-model="draft.value"
            type="password"
            autocomplete="new-password"
            class="w-full"
          />
        </UFormField>
        <UCheckbox
          v-model="hasSeveralLines"
          label="Several lines"
          description="For a private key or JSON. What you enter stays readable until you save."
          @update:model-value="handleLinesChange"
        />
      </UForm>
    </template>
    <template #footer>
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton
        type="submit"
        form="environment-secret-form"
        :label="secret ? 'Rotate' : 'Add'"
        :loading="saving"
      />
    </template>
  </USlideover>
</template>
