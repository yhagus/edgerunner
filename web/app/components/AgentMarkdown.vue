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
  <div class="agent-markdown"><Content /></div>
</template>

<style>
@layer components {
  .agent-markdown {
    overflow-wrap: anywhere;
    line-height: 1.6;

    > * + *,
    li > :is(ul, ol, pre, p + p),
    blockquote > * + * {
      margin-top: 0.75em;
    }
    :is(h3, h4, h5, h6) {
      color: var(--ui-text-highlighted);
      font-weight: 600;
    }
    h3 {
      font-size: 1.125em;
    }
    ul {
      list-style: disc;
    }
    ol {
      list-style: decimal;
    }
    :is(ul, ol) {
      padding-inline-start: 1.5em;
    }
    li + li {
      margin-top: 0.25em;
    }
    a {
      color: var(--ui-primary);
      text-decoration: underline;
      text-underline-offset: 2px;
    }
    blockquote {
      border-inline-start: 3px solid var(--ui-border-accented);
      padding-inline-start: 0.75em;
    }
    :is(code, pre) {
      background: var(--ui-bg-elevated);
      border-radius: var(--ui-radius);
      font-size: 0.8125rem;
    }
    code {
      padding: 0.1em 0.3em;
    }
    pre {
      overflow-x: auto;
      overflow-wrap: normal;
      padding: 0.75em;
    }
    pre code {
      padding: 0;
    }
    table {
      display: block;
      overflow-x: auto;
      overflow-wrap: normal;
    }
    :is(th, td) {
      border: 1px solid var(--ui-border);
      padding: 0.25em 0.75em;
      text-align: start;
    }
    hr {
      border-color: var(--ui-border);
    }
  }
}
</style>
