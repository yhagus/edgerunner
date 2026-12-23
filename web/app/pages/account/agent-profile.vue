<script setup lang="ts">
import type { NavigationMenuItem } from '@nuxt/ui'

definePageMeta({ permission: 'agent_profiles:read' })

const { data: profile, error, refresh } = useAgentProfile()

const root = '/account/agent-profile'
const route = useRoute()
const tabs = computed((): NavigationMenuItem[] => [
  { label: 'Instructions', icon: 'i-lucide-text', to: root, exact: true },
  {
    label: 'Skills',
    icon: 'i-lucide-sparkles',
    to: `${root}/skills`,
    // Stays marked while one Skill is open.
    active: route.path.startsWith(`${root}/skills`),
  },
  { label: 'Remote MCP', icon: 'i-lucide-cloud', to: `${root}/remote-mcp-servers` },
  { label: 'MCP Catalog', icon: 'i-lucide-plug', to: `${root}/mcp-catalog` },
])
</script>

<template>
  <AppPage title="Agent Profile">
    <template #toolbar>
      <UDashboardToolbar :ui="{ root: 'min-h-10 py-0' }">
        <UNavigationMenu
          aria-label="Agent Profile"
          :items="tabs"
          highlight
          class="-mx-2.5"
          :ui="{ linkLeadingIcon: 'max-sm:hidden' }"
        />
      </UDashboardToolbar>
    </template>

    <NuxtPage v-if="profile" :profile="profile" />
    <RequestError
      v-else-if="error"
      title="Your Agent Profile could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else role="status" aria-label="Loading your Agent Profile" class="space-y-3">
      <USkeleton class="h-5 w-full max-w-lg" />
      <USkeleton class="h-64 w-full" />
    </div>
  </AppPage>
</template>
