<script setup lang="ts">
import type { NavigationMenuItem } from '@nuxt/ui'

/** Switches between the lists of Projects. The search stays, the page starts again. */
const props = defineProps<{ scope: ProjectScope }>()

const route = useRoute()
const { isAdministrator } = usePermissions()

function scopeItem(scope: ProjectScope, label: string, icon: string): NavigationMenuItem {
  const { page: _firstPageAgain, ...query } = route.query
  return { label, icon, to: { query: { ...query, scope } }, active: props.scope === scope }
}

/** The second group stands apart at the other end. */
const items = computed((): NavigationMenuItem[][] => {
  const everyday = [
    scopeItem('accessible', 'All accessible', 'i-lucide-folders'),
    scopeItem('owned', 'My Projects', 'i-lucide-folder'),
    scopeItem('shared', 'Shared with me', 'i-lucide-users'),
  ]
  if (!isAdministrator.value) return [everyday]
  return [everyday, [scopeItem('all', 'All Projects', 'i-lucide-shield')]]
})
</script>

<template>
  <UDashboardToolbar :ui="{ root: 'min-h-10 py-0' }">
    <UNavigationMenu
      aria-label="Project lists"
      :items="items"
      highlight
      class="-mx-2.5 flex-1"
      :ui="{ linkLeadingIcon: 'max-sm:hidden' }"
    />
  </UDashboardToolbar>
</template>
