<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { ApiError, describeError, formErrors } from '~/api/api-error'

definePageMeta({ layout: 'auth', signedOutOnly: true })
useHead({ title: 'Create an account' })

const registrationErrors = {
  AUTH_REGISTRATION_DISABLED: 'Self-registration has been turned off.',
  USER_EMAIL_TAKEN: 'An account with this email address already exists.',
}

const schema = v.object({
  name: personNameSchema,
  email: emailSchema,
  password: newPasswordSchema,
})

const { $publicApi } = useNuxtApp()
const { signIn } = useSession()

const account = reactive({ name: '', email: '', password: '' })
const failure = ref<string>()
const awaitsVerification = ref(false)
const form = useTemplateRef('form')

const { data: settings, error: settingsError, refresh } = useAuthSettings()

async function handleSubmit({ data }: FormSubmitEvent<v.InferOutput<typeof schema>>) {
  failure.value = undefined
  try {
    await $publicApi.POST('/api/v1/auth/register', { body: data })
    await signIn(data)
  } catch (error) {
    if (error instanceof ApiError && error.code === 'AUTH_EMAIL_NOT_VERIFIED') {
      awaitsVerification.value = true
      return
    }
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error, registrationErrors)
    return
  }
  await navigateTo('/', { replace: true })
}
</script>

<template>
  <div class="space-y-5">
    <h1 class="text-lg font-semibold text-highlighted">Create an account</h1>

    <RequestError
      v-if="settingsError"
      title="Registration could not load"
      :error="settingsError"
      @retry="refresh()"
    />
    <USkeleton v-else-if="!settings" class="h-48" />
    <p v-else-if="!settings.selfRegistrationEnabled" class="text-sm text-muted">
      Self-registration is turned off. Ask an administrator for an account.
    </p>
    <p v-else-if="awaitsVerification" role="status" class="text-sm text-muted">
      Your account is ready. Open the link that we mailed to {{ account.email }}, then sign in.
    </p>
    <template v-else>
      <p class="text-sm text-muted">
        New accounts start read-only. An administrator can change your role.
      </p>
      <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
      <!-- Validates on submit only: a message that appears on blur would move the
         button or link that is being clicked. -->
      <UForm
        ref="form"
        :schema="schema"
        :state="account"
        :validate-on="[]"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UFormField label="Name" name="name">
          <UInput v-model="account.name" autocomplete="name" autofocus class="w-full" size="md" />
        </UFormField>
        <UFormField label="Email" name="email">
          <UInput
            v-model="account.email"
            type="email"
            autocomplete="username"
            class="w-full"
            size="md"
          />
        </UFormField>
        <UFormField label="Password" name="password" help="At least 8 characters">
          <UInput
            v-model="account.password"
            type="password"
            autocomplete="new-password"
            class="w-full"
            size="md"
          />
        </UFormField>
        <UButton type="submit" label="Create account" block size="md" loading-auto />
      </UForm>
    </template>

    <p class="text-sm text-muted">
      Have an account? <ULink to="/login" class="text-primary">Sign in</ULink>
    </p>
  </div>
</template>
