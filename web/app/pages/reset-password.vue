<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { ApiError, describeError } from '~/api/api-error'

definePageMeta({ layout: 'auth', public: true })
useHead({ title: 'Reset password' })

const { $publicApi } = useNuxtApp()
const token = useRoute().query.token
const schema = v.object({ password: newPasswordSchema })
const state = reactive({ password: '' })
const failure = ref<string>()
const invalid = ref(false)
const complete = ref(false)

async function reset({ data }: FormSubmitEvent<v.InferOutput<typeof schema>>) {
  if (typeof token !== 'string') return
  failure.value = undefined
  try {
    await $publicApi.POST('/api/v1/auth/password/reset', {
      body: { token, password: data.password },
    })
    state.password = ''
    complete.value = true
  } catch (error) {
    if (error instanceof ApiError && error.code === 'AUTH_INVALID_TOKEN') invalid.value = true
    else failure.value = describeError(error)
  }
}
</script>

<template>
  <div class="space-y-5">
    <h1>{{ complete ? 'Password updated' : 'Reset password' }}</h1>
    <p v-if="complete" role="status" class="text-muted">
      You’ve been signed out on all devices. Sign in with your new password.
    </p>
    <template v-else-if="invalid || typeof token !== 'string' || !token">
      <p role="alert">This reset link is missing, expired or already used.</p>
      <AuthMailRequest purpose="reset" />
    </template>
    <template v-else>
      <p class="text-muted">Choose a new password. This will sign you out on all devices.</p>
      <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
      <UForm :schema="schema" :state="state" :validate-on="[]" @submit="reset">
        <AuthPassword v-model="state.password" autofocus />
        <UButton type="submit" label="Reset password" class="action" loading-auto />
      </UForm>
    </template>
    <p class="alternate"><ULink to="/login" external>Back to sign in</ULink></p>
  </div>
</template>
