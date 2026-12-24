<script setup lang="ts">
/** What a turn ran with: Target Environment, model and the commits of the code. */
defineProps<{ turn: ChatTurn }>()

const projectId = useProject().value.id

function filesLink({ repositoryId, commit }: ChatTurn['repositories'][number]) {
  return explorerLink(projectId, repositoryId, { ref: commit })
}
</script>

<template>
  <ul role="list" aria-label="Used by this turn" class="flex flex-wrap gap-x-3 gap-y-0.5 text-xs">
    <li v-if="turn.targetEnvironmentName" class="flex items-center gap-1 text-muted">
      <UIcon name="i-lucide-server" class="shrink-0" />
      <span class="wrap-anywhere">{{ turn.targetEnvironmentName }}</span>
    </li>
    <li v-if="turn.model" class="flex items-center gap-1 text-muted">
      <UIcon name="i-lucide-cpu" class="shrink-0" />
      <span class="wrap-anywhere">{{ turn.model }}</span>
    </li>
    <li v-if="turn.slowMotionMs > 0" class="flex items-center gap-1 text-muted">
      <UIcon name="i-lucide-turtle" class="shrink-0" /> Slow motion
    </li>
    <li v-for="repository in turn.repositories" :key="repository.repositoryId">
      <NuxtLink
        :to="filesLink(repository)"
        :title="`Browse ${repository.repositoryName} at ${repository.commit}`"
        class="inline-flex flex-wrap items-center gap-x-1 text-muted hover:text-default hover:underline"
      >
        <UIcon name="i-lucide-git-branch" class="shrink-0" />
        <span class="wrap-anywhere">{{ repository.repositoryName }}</span>
        <span class="font-mono wrap-anywhere">{{ refLabel(repository.ref) }}</span>
        <span v-if="!isCommitSha(repository.ref)" class="font-mono">
          @ {{ shortSha(repository.commit) }}
        </span>
        <span v-if="repository.source === 'override'" class="text-primary">(override)</span>
      </NuxtLink>
    </li>
  </ul>
</template>
