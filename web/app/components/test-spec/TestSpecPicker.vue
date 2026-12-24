<script setup lang="ts">
/** Chooses Test Specs among the QA Assets of the open Project. */
const props = defineProps<{
  /** Where to look first. */
  folder: string
}>()
const selected = defineModel<string[]>({ required: true })

const open = ref(false)

function remove(path: string) {
  selected.value = selected.value.filter((other) => other !== path)
}
</script>

<template>
  <div class="space-y-2">
    <ul
      v-if="selected.length > 0"
      role="list"
      aria-label="Chosen Test Specs"
      class="divide-y divide-default rounded-md border border-default"
    >
      <li v-for="path in selected" :key="path" class="flex items-center gap-2 py-0.5 ps-3 pe-1">
        <span class="min-w-0 flex-1 font-mono text-xs break-all">{{ path }}</span>
        <UButton
          icon="i-lucide-x"
          color="neutral"
          variant="ghost"
          :aria-label="`Remove ${path}`"
          @click="remove(path)"
        />
      </li>
    </ul>
    <UModal
      v-model:open="open"
      title="Choose Test Specs"
      description="Only files that Playwright finds tests in are listed: *.spec.ts and *.test.ts."
      scrollable
      :ui="{ footer: 'justify-end' }"
    >
      <UButton
        label="Choose Test Specs"
        icon="i-lucide-list-checks"
        color="neutral"
        variant="outline"
      />
      <template #body>
        <TestSpecTree v-model="selected" :folder="props.folder" />
      </template>
      <template #footer>
        <UButton label="Done" @click="open = false" />
      </template>
    </UModal>
  </div>
</template>
