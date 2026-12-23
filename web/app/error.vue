<script setup lang="ts">
import type { NuxtError } from '#app'
import { ApiError, describeError } from '~/api/api-error'

const props = defineProps<{ error: NuxtError }>()

const { profile } = useSession()

const page = computed(() => {
  if (props.error.status === 403) {
    return {
      title: 'You do not have access to this page',
      description: 'An administrator can change what your role allows.',
      icon: 'i-lucide-lock',
    }
  }
  if (props.error.status === 404) {
    return {
      title: 'Page not found',
      description: 'The link may be outdated.',
      icon: 'i-lucide-search-x',
    }
  }
  return {
    title: 'The dashboard could not load',
    description: describeError(props.error.cause),
    icon: 'i-lucide-circle-alert',
  }
})

const action = computed(() =>
  props.error.cause instanceof ApiError
    ? { label: 'Try again', onClick: () => window.location.reload() }
    : { label: 'Go to the start page', onClick: () => clearError({ redirect: '/' }) },
)

useHead({ title: () => page.value.title })
</script>

<template>
  <UApp>
    <NuxtLayout :name="profile ? 'default' : 'auth'">
      <UEmpty
        variant="naked"
        class="flex-1"
        :icon="page.icon"
        :title="page.title"
        :description="page.description"
        :actions="[{ ...action, color: 'neutral', variant: 'outline' }]"
      />
    </NuxtLayout>
  </UApp>
</template>
