<script setup lang="ts">
import { ApiError, describeError } from '~/api/api-error'

definePageMeta({ layout: 'auth', public: true })
useHead({ title: 'Verify email' })

const { $publicApi } = useNuxtApp()
const token = useRoute().query.token
const failure = ref<string>()
const invalid = ref(false)
const verified = ref(false)

// Require a deliberate click so previewing an email cannot spend its single-use link.
async function verify() {
  if (typeof token !== 'string') return
  failure.value = undefined
  try {
    await $publicApi.POST('/api/v1/auth/email/verify', { body: { token } })
    verified.value = true
  } catch (error) {
    if (error instanceof ApiError && error.code === 'AUTH_INVALID_TOKEN') invalid.value = true
    else failure.value = describeError(error)
  }
}
</script>

<template>
  <div class="space-y-5">
    <h1>{{ verified ? 'Email verified' : 'Verify your email' }}</h1>
    <p v-if="verified" role="status" class="text-muted">You can now sign in to Edgerunner.</p>
    <template v-else-if="invalid || typeof token !== 'string' || !token">
      <p v-if="invalid" role="alert">This verification link is invalid, expired or already used.</p>
      <AuthMailRequest purpose="verify" />
    </template>
    <template v-else>
      <p class="text-muted">Confirm this email address to finish setting up your account.</p>
      <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
      <UButton label="Verify email" class="action" loading-auto @click="verify" />
    </template>
    <p class="alternate"><ULink to="/login">Back to sign in</ULink></p>
  </div>
</template>
