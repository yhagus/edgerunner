<script setup lang="ts">
import { NuxtLink } from '#components'

/**
 * Shows Markdown that the agent wrote, see `createMarkdownRenderer`. Code that
 * it cites links to the Repository Explorer.
 */
const props = defineProps<{ source: string; repositories: readonly CitedRepository[] }>()

const projectId = useProject().value.id

const render = computed(() =>
  createMarkdownRenderer({
    repositories: props.repositories,
    pageLink: (to, content) => h(NuxtLink, { to }, () => content),
    citationLink: ({ repositoryId, commit, path, lines }, content) =>
      h(
        NuxtLink,
        { to: explorerLink(projectId, repositoryId, { ref: commit, path, lines }) },
        () => content,
      ),
  }),
)
const content = computed(() => render.value(props.source))
const Content = () => content.value
</script>

<template>
  <MarkdownBody><Content /></MarkdownBody>
</template>
