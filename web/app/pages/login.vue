<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { ApiError, describeError } from '~/api/api-error'

definePageMeta({ layout: 'auth', signedOutOnly: true })
useHead({ title: 'Sign in' })

const signInErrors = {
  AUTH_INVALID_CREDENTIALS: 'That email and password do not match an account.',
  AUTH_ACCOUNT_DEACTIVATED: 'This account is deactivated. Ask an administrator to reactivate it.',
  AUTH_EMAIL_NOT_VERIFIED: 'Verify your email address first, with the link we mailed you.',
}

const schema = v.object({
  email: emailSchema,
  password: v.pipe(v.string(), v.nonEmpty('Enter your password')),
})

const route = useRoute()
const { signIn } = useSession()

const credentials = reactive({ email: '', password: '' })
const failure = ref<string>()

const { data: settings } = useAuthSettings()

async function handleSubmit({ data }: FormSubmitEvent<v.InferOutput<typeof schema>>) {
  failure.value = undefined
  try {
    await signIn(data)
  } catch (error) {
    failure.value = describeSignInError(error)
    return
  }
  await navigateTo(returnPath(route.query.redirect), { replace: true })
}

function describeSignInError(error: unknown): string {
  // A password that the API would never accept is simply a wrong password.
  if (error instanceof ApiError && error.code === 'VALIDATION_FAILED') {
    return signInErrors.AUTH_INVALID_CREDENTIALS
  }
  return describeError(error, signInErrors)
}
</script>

<template>
  <div class="space-y-5">
    <h1 class="text-lg font-semibold text-highlighted">Sign in</h1>

    <UAlert
      v-if="route.query.ended && !failure"
      role="status"
      color="neutral"
      variant="subtle"
      title="Your Login Session has ended. Sign in again to continue."
    />
    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />

    <!-- Validates on submit only: a message that appears on blur would move the
         button or link that is being clicked. -->
    <UForm
      :schema="schema"
      :state="credentials"
      :validate-on="[]"
      class="space-y-4"
      @submit="handleSubmit"
    >
      <UFormField label="Email" name="email">
        <UInput
          v-model="credentials.email"
          type="email"
          autocomplete="username"
          autofocus
          class="w-full"
          size="md"
        />
      </UFormField>
      <UFormField label="Password" name="password">
        <UInput
          v-model="credentials.password"
          type="password"
          autocomplete="current-password"
          class="w-full"
          size="md"
        />
      </UFormField>
      <UButton type="submit" label="Sign in" block size="md" loading-auto />
    </UForm>

    <p v-if="settings?.selfRegistrationEnabled" class="text-sm text-muted">
      No account yet? <ULink to="/register" class="text-primary">Create an account</ULink>
    </p>
  </div>
</template>
