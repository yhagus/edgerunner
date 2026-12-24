<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'

const props = defineProps<{
  commit: Pick<GitCommit, 'sha' | 'message'> & {
    author: Pick<GitCommit['author'], 'name' | 'time'>
  }
  commitLink: RouteLocationRaw
  /** The files as they were at this commit. */
  filesLink: RouteLocationRaw
}>()

defineSlots<{
  /** Follows the author's name. */
  attribution?(): unknown
  actions?(): unknown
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
      <p class="text-xs wrap-anywhere text-muted">
        {{ commit.author.name }}
        <slot name="attribution" />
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
    <slot name="actions" />
  </li>
</template>
