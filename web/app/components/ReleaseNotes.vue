<script setup lang="ts">
import source from '../../../CHANGELOG.md?raw'

const props = defineProps<{ preview?: boolean }>()
const releases = parseReleases(source)
const visible = computed(() => (props.preview ? releases.slice(0, 1) : releases))
const render = createMarkdownRenderer({
  repositories: [],
  pageLink: (_, content) => content,
  citationLink: (_, content) => content,
})
</script>

<template>
  <div class="divide-y divide-default text-sm">
    <article v-for="release in visible" :key="release.title" class="py-6 first:pt-0">
      <h2 class="mb-4 text-xl font-semibold text-highlighted">{{ release.title }}</h2>
      <MarkdownBody>
        <component :is="() => render(preview ? previewNotes(release.notes) : release.notes)" />
      </MarkdownBody>
    </article>
    <p v-if="!visible.length" class="text-muted">No releases yet.</p>
  </div>
</template>
