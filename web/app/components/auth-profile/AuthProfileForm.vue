<script setup lang="ts">
import type { FormSubmitEvent } from '@nuxt/ui'
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'
import type { AuthProfileInput, AuthProfileScope } from '~/utils/auth-profile'

/** Creates an Auth Profile. */
const props = defineProps<{ scope: AuthProfileScope }>()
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

watch(open, (isOpen) => {
  if (!isOpen) return
  failure.value = undefined
  Object.assign(input, {
    name: '',
    baseUrl: '',
    authToken: '',
    allowedModels: [],
    defaultModel: '',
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
    const saved = await unwrap(api.POST(`/api/v1/auth-profiles/${props.scope}`, { body: data }))
    toast.add({ title: `Created ${saved.name}`, color: 'success' })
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
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="`Create ${scope} Auth Profile`"
    description="An endpoint, its token and the models that the agent may use there."
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="auth-profile-form"
        ref="form"
        :schema="newAuthProfileSchema"
        :state="input"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Name" name="name">
          <UInput v-model="input.name" autocomplete="off" class="w-full" />
        </UFormField>
        <UFormField
          label="Base URL"
          name="baseUrl"
          description="An https address, or http inside your network."
        >
          <UInput
            v-model="input.baseUrl"
            type="url"
            inputmode="url"
            autocomplete="off"
            placeholder="https://gateway.company.com"
            class="w-full"
          />
        </UFormField>
        <UFormField
          label="Auth token"
          name="authToken"
          description="It is encrypted when you save, and nobody can see it again."
        >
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
      <UButton type="submit" form="auth-profile-form" label="Create" :loading="saving" />
    </template>
  </USlideover>
</template>
