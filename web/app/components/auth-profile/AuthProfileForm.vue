<script setup lang="ts">
import type { FormSubmitEvent } from '@nuxt/ui'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'
import type { AuthProfileInput, AuthProfileScope } from '~/utils/auth-profile'

/** Creates an Auth Profile, or edits `authProfile` when there is one. */
const props = defineProps<{ scope: AuthProfileScope; authProfile?: Schemas['AuthProfileView'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()

const nameTakenMessages = {
  shared: 'Another shared Auth Profile already has this name.',
  personal: 'You already have an Auth Profile with this name.',
}
/** Models are typed one by one or pasted as a list. */
const modelDelimiter = /[\s,]+/

const api = useApi()
const toast = useToast()

const input = reactive<AuthProfileInput>({
  name: '',
  baseUrl: '',
  authToken: '',
  allowedModels: [],
  defaultModel: '',
})
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

// The API refuses to send a saved token to an address it was not entered for.
const baseUrlChanged = computed(
  () => props.authProfile !== undefined && isOtherBaseUrl(input.baseUrl, props.authProfile.baseUrl),
)
const schema = computed(() =>
  authProfileSchema({ tokenRequired: !props.authProfile || baseUrlChanged.value }),
)

const baseUrlDescription = computed(() => {
  const rule = 'An https address, or http inside your network.'
  return props.authProfile ? `${rule} Changing it requires the auth token again.` : rule
})
const tokenDescription = computed(() => {
  if (!props.authProfile) return 'It is encrypted when you save, and nobody can see it again.'
  if (baseUrlChanged.value) {
    return 'The saved token only works with the old base URL. Enter the token for the new one.'
  }
  return 'A token is saved and cannot be shown. Leave this empty to keep it, or enter a new one to replace it.'
})

watch(open, (isOpen) => {
  // Also on closing, so that the page does not hold on to a token.
  input.authToken = ''
  if (!isOpen) return
  // The toast of the last save would cover the buttons of this form.
  toast.clear()
  failure.value = undefined
  Object.assign(input, {
    name: props.authProfile?.name ?? '',
    baseUrl: props.authProfile?.baseUrl ?? '',
    allowedModels: [...(props.authProfile?.allowedModels ?? [])],
    defaultModel: props.authProfile?.defaultModel ?? '',
  })
})

function handleModelsChange(models: string[]) {
  // Pasting a list that ends with a delimiter adds an empty model.
  input.allowedModels = models.filter((model) => model !== '')
  input.defaultModel = defaultModelOf(input.allowedModels, input.defaultModel)
  if (input.defaultModel) form.value?.clear('defaultModel')
}

async function handleSubmit({ data }: FormSubmitEvent<AuthProfileInput>) {
  failure.value = undefined
  saving.value = true
  try {
    const saved = await save(data)
    toast.add({
      title: props.authProfile ? `Saved ${saved.name}` : `Created ${saved.name}`,
      color: 'success',
    })
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error, {
      AUTH_PROFILE_NAME_TAKEN: nameTakenMessages[props.scope],
    })
    return
  } finally {
    saving.value = false
  }
  open.value = false
  emit('saved')
}

function save(data: AuthProfileInput) {
  if (!props.authProfile) {
    return unwrap(api.POST(`/api/v1/auth-profiles/${props.scope}`, { body: data }))
  }
  return unwrap(
    api.PATCH(`/api/v1/auth-profiles/${props.scope}/{id}`, {
      params: { path: { id: props.authProfile.id } },
      body: { ...data, authToken: data.authToken || undefined },
    }),
  )
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="authProfile ? `Edit ${authProfile.name}` : `Create ${scope} Auth Profile`"
    description="An endpoint, its token and the models that the agent may use there."
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="auth-profile-form"
        ref="form"
        :schema="schema"
        :state="input"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Name" name="name">
          <UInput v-model="input.name" autocomplete="off" class="w-full" />
        </UFormField>
        <UFormField label="Base URL" name="baseUrl" :description="baseUrlDescription">
          <UInput
            v-model="input.baseUrl"
            type="url"
            inputmode="url"
            autocomplete="off"
            placeholder="https://gateway.company.com"
            class="w-full"
          />
        </UFormField>
        <UFormField label="Auth token" name="authToken" :description="tokenDescription">
          <UInput
            v-model="input.authToken"
            type="password"
            autocomplete="new-password"
            class="w-full"
          />
        </UFormField>
        <UFormField
          label="Allowed models"
          name="allowedModels"
          :error-pattern="/^allowedModels\b/"
          description="Names as the endpoint knows them. Press Enter after each one, or paste a list."
        >
          <UInputTags
            :model-value="input.allowedModels"
            :delimiter="modelDelimiter"
            add-on-paste
            add-on-blur
            class="w-full"
            @update:model-value="handleModelsChange"
          />
        </UFormField>
        <UFormField label="Default model" name="defaultModel">
          <USelect
            v-model="input.defaultModel"
            :items="input.allowedModels"
            :disabled="input.allowedModels.length === 0"
            :placeholder="
              input.allowedModels.length === 0 ? 'Add an allowed model first' : 'Choose a model'
            "
            class="w-full"
          />
        </UFormField>
      </UForm>
    </template>
    <template #footer>
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton
        type="submit"
        form="auth-profile-form"
        :label="authProfile ? 'Save' : 'Create'"
        :loading="saving"
      />
    </template>
  </USlideover>
</template>
