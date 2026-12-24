<script setup lang="ts">
import type { FileTreeNode } from '~/components/FileTree.vue'

/** The Test Specs and folders in one folder. Renders itself for each folder in it. */
const props = defineProps<{ nodes: FileTreeNode[] }>()
const selected = defineModel<string[]>({ required: true })
/** Paths of the open folders. */
const expanded = defineModel<string[]>('expanded', { required: true })

const folders = computed(() => props.nodes.filter(({ children }) => children))
const testSpecs = computed(() =>
  props.nodes.filter(({ children, path }) => !children && isTestSpec(path)),
)

function toggled(paths: string[], path: string): string[] {
  return paths.includes(path) ? paths.filter((other) => other !== path) : [...paths, path]
}
</script>

<template>
  <ul role="list" class="space-y-1">
    <li v-for="{ path, name, children, note } in folders" :key="path">
      <UButton
        :label="name"
        :icon="expanded.includes(path) ? 'i-lucide-folder-open' : 'i-lucide-folder'"
        color="neutral"
        variant="ghost"
        class="-ms-2.5"
        :aria-expanded="expanded.includes(path)"
        @click="expanded = toggled(expanded, path)"
      />
      <div v-if="expanded.includes(path)" class="border-s border-default ps-4">
        <p v-if="note" class="py-1 text-xs text-muted">{{ note }}</p>
        <TestSpecFolder
          v-if="children"
          v-model="selected"
          v-model:expanded="expanded"
          :nodes="children"
        />
      </div>
    </li>
    <li v-for="{ path, name } in testSpecs" :key="path" class="py-1">
      <UCheckbox
        :model-value="selected.includes(path)"
        :label="name"
        :aria-label="path"
        :ui="{ label: 'font-mono text-xs break-all' }"
        @update:model-value="selected = toggled(selected, path)"
      />
    </li>
    <li v-if="nodes.length > 0 && folders.length + testSpecs.length === 0">
      <p class="py-1 text-xs text-muted">No Test Specs here</p>
    </li>
  </ul>
</template>
