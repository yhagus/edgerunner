<script setup lang="ts">
import type { NavigationMenuItem } from '@nuxt/ui'

const workspace = useNavigation('workspace')
const administration = useNavigation('administration')
const account = useNavigation('account')

const groups = computed(() =>
  [
    { label: 'Workspace', entries: workspace.value },
    { label: 'Administration', entries: administration.value },
    { label: 'Account', entries: account.value },
  ]
    .filter(({ entries }) => entries.length > 0)
    .map(({ label, entries }): NavigationMenuItem[] => [{ label, type: 'label' }, ...entries]),
)
</script>

<template>
  <UDashboardSidebar
    collapsible
    :default-size="15"
    :collapsed-size="4"
    :ui="{
      root: 'bg-muted',
      header: 'px-3',
      body: 'px-2',
      footer: 'border-t border-default px-2',
    }"
  >
    <template #header="{ collapsed }">
      <p v-if="!collapsed" class="flex-1 truncate ps-1 text-sm font-semibold text-highlighted">
        QA Web Agent
      </p>
      <UDashboardSidebarCollapse />
    </template>

    <template #default="{ collapsed }">
      <nav aria-label="Main">
        <UNavigationMenu
          :items="groups"
          :collapsed="collapsed"
          orientation="vertical"
          tooltip
          :ui="{ label: 'text-muted font-medium' }"
        />
      </nav>
    </template>

    <template #footer="{ collapsed }">
      <UserMenu :collapsed="collapsed" />
    </template>
  </UDashboardSidebar>
</template>
