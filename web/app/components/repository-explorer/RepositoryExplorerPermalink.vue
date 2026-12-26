<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'

/** Copies a link that names commits instead of branches, so it never shows other code. */
const props = defineProps<{ to: RouteLocationRaw }>()

const router = useRouter()
const toast = useToast()

async function handleCopy() {
  const link = new URL(router.resolve(props.to).href, window.location.origin).href
  try {
    await navigator.clipboard.writeText(link)
    toast.add({ title: 'Copied the permanent link', color: 'success' })
  } catch {
    // Browsers refuse this on a page without HTTPS. Show the link instead.
    toast.add({ title: 'Copy this permanent link', description: link, duration: 0 })
  }
}
</script>

<template>
  <UTooltip text="Copy a link to this exact commit">
    <UButton
      label="Copy permanent link"
      icon="i-lucide-link"
      color="neutral"
      variant="outline"
      :ui="{ label: '@max-3xl/explorer:sr-only' }"
      @click="handleCopy"
    />
  </UTooltip>
</template>
