<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { describeError } from '~/api/api-error'

const props = defineProps<{ purpose: 'reset' | 'verify' }>()
const { $publicApi } = useNuxtApp()
const schema = v.object({ email: emailSchema })
const state = reactive({ email: '' })
const failure = ref<string>()
const sent = ref(false)

async function send({ data }: FormSubmitEvent<v.InferOutput<typeof schema>>) {
  failure.value = undefined
  try {
    if (props.purpose === 'reset') {
      await $publicApi.POST('/api/v1/auth/password/forgot', { body: data })
    } else {
      await $publicApi.POST('/api/v1/auth/email/resend', { body: data })
    }
    sent.value = true
  } catch (error) {
    failure.value = describeError(error)
  }
}
</script>

<template>
  <div class="space-y-5">
    <template v-if="sent">
      <p role="status" class="text-muted">
        {{
          purpose === 'reset'
            ? 'If an account uses this email, you’ll receive a password reset link.'
            : 'If this account still needs verification, you’ll receive a new link.'
        }}
        Check your inbox and spam folder.
      </p>
      <UButton
        variant="link"
        class="p-0 text-base cursor-pointer"
        label="Use another email"
        @click="sent = false"
      />
    </template>
    <template v-else>
      <p class="text-muted">
        {{
          purpose === 'reset'
            ? 'Enter your account email to get a password reset link.'
            : 'Enter your account email to get a new verification link.'
        }}
      </p>
      <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
      <UForm :schema="schema" :state="state" :validate-on="[]" @submit="send">
        <UFormField label="Email" name="email">
          <UInput
            v-model="state.email"
            type="email"
            autocomplete="username"
            autofocus
            class="w-full"
            size="xl"
          />
        </UFormField>
        <UButton
          type="submit"
          :label="purpose === 'reset' ? 'Send reset link' : 'Send verification link'"
          class="action"
          trailing-icon="i-lucide-arrow-right"
          loading-auto
        />
      </UForm>
    </template>
  </div>
</template>
