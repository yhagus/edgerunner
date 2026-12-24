<script setup lang="ts">
import { unwrap } from '~/api/api-client'

definePageMeta({
  // QA Engineers may read the limits, but only administrators have use for this page.
  permission: 'runner_settings:update',
  navigation: {
    section: 'administration',
    label: 'Runner limits',
    icon: 'i-lucide-gauge',
    order: 60,
  },
})

const api = useApi()
const {
  data: settings,
  error,
  refresh,
} = useAsyncData('runner-settings', () => unwrap(api.GET('/api/v1/runner-settings')))
</script>

<template>
  <AppPage title="Runner limits">
    <RequestError
      v-if="error"
      title="The runner limits could not load"
      :error="error"
      @retry="refresh()"
    />
    <div
      v-else-if="!settings"
      role="status"
      aria-label="Loading the runner limits"
      class="space-y-3"
    >
      <USkeleton class="h-12 w-full max-w-2xl" />
      <USkeleton class="h-96 w-full max-w-2xl" />
    </div>
    <!-- Starts anew with what was saved. -->
    <RunnerSettingsForm
      v-else
      :key="settings.updatedAt ?? 'configuration'"
      :settings="settings"
      @saved="(saved) => (settings = saved)"
    />
  </AppPage>
</template>
