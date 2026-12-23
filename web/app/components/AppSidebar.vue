<script setup lang="ts">
import type { NavigationMenuItem } from '@nuxt/ui'
import type { NavigationItem } from '~/utils/navigation'

const route = useRoute()
const router = useRouter()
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
    .map(({ label, entries }): NavigationMenuItem[] => [
      { label, type: 'label' },
      ...entries.map((entry) => ({ ...entry, active: isOpen(entry) })),
    ]),
)

/** Marks an entry also on the pages below it, such as Projects while one is open. */
function isOpen({ to }: NavigationItem): boolean {
  const { path } = router.resolve(to)
  return route.path === path || route.path.startsWith(`${path}/`)
}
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
      <UNavigationMenu
        aria-label="Main"
        :items="groups"
        :collapsed="collapsed"
        orientation="vertical"
        tooltip
        :ui="{ label: 'text-muted font-medium' }"
      />
    </template>

    <template #footer="{ collapsed }">
      <UserMenu :collapsed="collapsed" />
    </template>
  </UDashboardSidebar>
</template>
