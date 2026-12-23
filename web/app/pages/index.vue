<script setup lang="ts">
/** Opens the first page of the navigation that the user may see. */
definePageMeta({
  middleware() {
    for (const section of ['workspace', 'administration', 'account'] as const) {
      const [firstEntry] = useNavigation(section).value
      if (firstEntry) return navigateTo(firstEntry.to, { replace: true })
    }
  },
})
</script>

<template>
  <div />
</template>
