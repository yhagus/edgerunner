<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'

const props = defineProps<{
  commit: GitCommit
  commitLink: RouteLocationRaw
  /** The files as they were at this commit. */
  filesLink: RouteLocationRaw
}>()

const subject = computed(() => commitSubject(props.commit))
</script>

<template>
  <li class="flex items-center gap-3 px-3 py-2">
    <div class="min-w-0 flex-1">
      <NuxtLink
        :to="commitLink"
        class="block truncate text-sm font-medium text-highlighted hover:underline"
      >
        {{ subject }}
      </NuxtLink>
      <p class="truncate text-xs text-muted">
        {{ commit.author.name }}
        <template v-if="commit.author.time">
          · <NuxtTime :datetime="commit.author.time" relative numeric="auto" title />
        </template>
      </p>
    </div>
    <code class="shrink-0 text-xs text-muted" :title="commit.sha">{{ shortSha(commit.sha) }}</code>
    <UTooltip text="Browse the files at this commit">
      <UButton
        icon="i-lucide-folder-code"
        color="neutral"
        variant="ghost"
        :to="filesLink"
        :aria-label="`Browse the files at ${shortSha(commit.sha)}`"
      />
    </UTooltip>
  </li>
</template>
