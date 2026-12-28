<script setup lang="ts">
/**
 * The frame of every signed-in page: title, actions and scrolling content.
 * The `toolbar` slot is a row under the title, for tabs or filters.
 */
const props = defineProps<{ title: string }>()

defineSlots<{ default(): unknown; actions?(): unknown; toolbar?(): unknown }>()

useHead({ title: () => props.title })
</script>

<template>
  <UDashboardPanel :ui="{ body: 'gap-4 sm:gap-4 sm:p-6' }">
    <template #header>
      <UDashboardNavbar :title="title">
        <template #right>
          <slot name="actions" />
          <ChangelogButton />
        </template>
      </UDashboardNavbar>
      <slot name="toolbar" />
    </template>
    <template #body>
      <slot />
    </template>
  </UDashboardPanel>
</template>
