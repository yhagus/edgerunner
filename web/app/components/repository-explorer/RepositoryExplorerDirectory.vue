<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'

/** Lists one directory. On narrow screens it takes the place of the tree. */
const props = defineProps<{
  tree: GitTree
  linkToPath: (path: string) => RouteLocationRaw
}>()

const icons: Record<string, string> = {
  directory: 'i-lucide-folder',
  symlink: 'i-lucide-file-symlink',
  submodule: 'i-lucide-folder-git-2',
}

const label = computed(() => `Contents of ${props.tree.path || 'the root directory'}`)
</script>

<template>
  <div class="min-h-0 flex-1 overflow-y-auto">
    <p v-if="tree.truncated" class="border-b border-default px-3 py-2 text-sm text-muted">
      This directory has {{ tree.totalEntries }} entries. Only the first
      {{ tree.entries.length }} are shown.
    </p>
    <ul role="list" :aria-label="label" class="divide-y divide-default text-sm">
      <!-- A directory can have thousands of entries: only those in sight are laid out. -->
      <li
        v-for="entry in tree.entries"
        :key="entry.path"
        class="[contain-intrinsic-size:auto_2.25rem] [content-visibility:auto]"
      >
        <NuxtLink
          :to="linkToPath(entry.path)"
          class="flex h-9 items-center gap-2 px-3 -outline-offset-2 hover:bg-elevated/50 focus-visible:outline-2 focus-visible:outline-primary"
        >
          <UIcon :name="icons[entry.kind] ?? 'i-lucide-file'" class="size-4 shrink-0 text-dimmed" />
          <span class="truncate">{{ entry.name }}</span>
          <span v-if="entry.kind === 'file'" class="ms-auto shrink-0 text-xs text-muted">
            {{ byteSize(entry.size) }}
          </span>
        </NuxtLink>
      </li>
    </ul>
  </div>
</template>
