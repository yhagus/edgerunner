<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'
import { describeError } from '~/api/api-error'

defineProps<{ collapsed?: boolean }>()

const { profile, signOut } = useSession()
const colorMode = useColorMode()
const toast = useToast()

const themes = [
  { label: 'System', value: 'system', icon: 'i-lucide-monitor' },
  { label: 'Light', value: 'light', icon: 'i-lucide-sun' },
  { label: 'Dark', value: 'dark', icon: 'i-lucide-moon' },
]

const items = computed((): DropdownMenuItem[][] => [
  [{ label: profile.value?.email, type: 'label' }],
  themes.map(({ label, value, icon }) => ({
    label,
    icon,
    type: 'checkbox',
    checked: colorMode.preference === value,
    onSelect: () => (colorMode.preference = value),
  })),
  [{ label: 'Sign out', icon: 'i-lucide-log-out', onSelect: handleSignOut }],
])

async function handleSignOut() {
  try {
    await signOut()
  } catch (error) {
    toast.add({
      title: 'You are still signed in',
      description: describeError(error),
      color: 'error',
      icon: 'i-lucide-circle-alert',
    })
  }
}
</script>

<template>
  <UDropdownMenu
    :items="items"
    :content="{ side: 'top', align: 'start' }"
    :ui="{ content: 'w-56' }"
  >
    <UButton
      color="neutral"
      variant="ghost"
      class="w-full"
      :square="collapsed"
      :aria-label="`Account menu of ${profile?.name}`"
      icon="i-lucide-circle-user-round"
      :label="collapsed ? undefined : profile?.name"
      :trailing-icon="collapsed ? undefined : 'i-lucide-chevrons-up-down'"
      :ui="{ trailingIcon: 'ms-auto text-dimmed' }"
    />
  </UDropdownMenu>
</template>
