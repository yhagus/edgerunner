<script setup lang="ts">
import type { NuxtError } from '#app'
import AppPage from '~/components/AppPage.vue'
import { ApiError, describeError } from '~/api/api-error'

const props = defineProps<{ error: NuxtError }>()

const { profile } = useSession()

const page = computed(() => {
  if (props.error.status === 403) {
    return {
      heading: 'No access',
      title: 'You do not have access to this page',
      description: 'An administrator can change what your role allows.',
      icon: 'i-lucide-lock',
    }
  }
  if (props.error.status === 404) {
    return {
      heading: 'Not found',
      title: 'This page does not exist',
      description: 'The link may be outdated.',
      icon: 'i-lucide-search-x',
    }
  }
  return {
    heading: 'Error',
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

useHead({ title: () => page.value.heading })
</script>

<template>
  <UApp>
    <NuxtLayout :name="profile ? 'default' : 'auth'">
      <!-- Inside the page frame, a narrow screen keeps its menu button. -->
      <component :is="profile ? AppPage : 'div'" :title="page.heading">
        <UEmpty
          variant="naked"
          class="flex-1"
          :icon="page.icon"
          :title="page.title"
          :description="page.description"
          :actions="[{ ...action, color: 'neutral', variant: 'outline' }]"
        />
      </component>
    </NuxtLayout>
  </UApp>
</template>
