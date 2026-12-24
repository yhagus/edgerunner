<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'

/** Links to every directory above a path, and to the path itself. */
const props = defineProps<{
  /** Empty for the root directory. */
  path: string
  linkToPath: (path: string | undefined) => RouteLocationRaw
}>()

const items = computed(() => {
  const names = props.path ? props.path.split('/') : []
  return [
    { label: 'Root', to: props.linkToPath(undefined) },
    ...names.map((name, index) => ({
      label: name,
      to: props.linkToPath(names.slice(0, index + 1).join('/')),
    })),
  ]
})
</script>

<template>
  <UBreadcrumb
    :items="items"
    :ui="{
      list: 'flex-wrap',
      link: 'font-mono text-xs',
      linkLabel: 'whitespace-normal wrap-anywhere',
    }"
  />
</template>
