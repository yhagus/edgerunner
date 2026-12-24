<script setup lang="ts">
/** Limits commits and diffs to one file or directory. */
const props = defineProps<{
  path?: string
  /** A path that shows what to enter. */
  example?: string
}>()
const emit = defineEmits<{ change: [path: string | undefined] }>()

const typedPath = ref(props.path ?? '')

function handleSubmit() {
  emit('change', typedPath.value.trim() || undefined)
}
</script>

<template>
  <form class="flex max-w-xl items-center gap-2" @submit.prevent="handleSubmit">
    <UInput
      v-model="typedPath"
      icon="i-lucide-list-filter"
      aria-label="Only this file or directory"
      :placeholder="`Only this file or directory, such as ${example ?? 'src/cart'}`"
      class="flex-1"
      :ui="{ base: 'font-mono text-xs' }"
    />
    <UButton type="submit" label="Apply" color="neutral" variant="outline" />
    <UButton
      v-if="path"
      label="Show all files"
      color="neutral"
      variant="ghost"
      @click="emit('change', undefined)"
    />
  </form>
</template>
