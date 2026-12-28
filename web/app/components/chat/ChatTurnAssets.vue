<script setup lang="ts">
/** What became of the QA Asset files that the agent changed in a turn. */
const props = defineProps<{
  assets: ChatTurn['assets']
  /** See `ChatTurn`. */
  isWatched: boolean
}>()

const projectId = useProject().value.id

const commitLink = computed(() =>
  qaAssetLink(projectId, { view: 'commit', commit: props.assets.commitSha }),
)

/** Files that exist only on the server for a while, because nothing was committed. */
const loss = computed(() => {
  const { status, workspaceId } = props.assets
  if (status !== 'limit_reached' && status !== 'failed') return undefined
  const reason =
    status === 'limit_reached'
      ? 'There are too many files, or one is too large.'
      : 'The platform failed to store them, or you had lost access to the Project.'
  const rescue = workspaceId
    ? ` For about a day, whoever runs this platform can recover them from the Workspace ${workspaceId}.`
    : ''
  return reason + rescue
})

function savedLink(path: string) {
  return qaAssetLink(projectId, { ref: props.assets.commitSha, path })
}
</script>

<template>
  <UAlert
    v-if="loss"
    :role="isWatched ? 'alert' : undefined"
    color="error"
    variant="subtle"
    icon="i-lucide-file-x"
    title="The changes to QA Assets were not saved"
    :description="loss"
  />
  <p v-if="assets.commitSha" class="flex items-center gap-1.5 text-sm">
    <UIcon name="i-lucide-git-commit-horizontal" class="shrink-0 text-muted" />
    <span>
      The agent changed QA Assets in commit
      <NuxtLink :to="commitLink" class="font-mono text-primary hover:underline">{{
        shortSha(assets.commitSha)
      }}</NuxtLink>
    </span>
  </p>
  <div
    v-if="assets.conflictsTotal > 0"
    class="space-y-1 rounded-md bg-warning/10 px-3 py-2 text-sm"
  >
    <p class="font-medium">Somebody else changed the same files during the turn</p>
    <p>Their version stays. Compare it with what the agent wrote:</p>
    <ul role="list" aria-label="Conflicts" class="list-disc space-y-0.5 ps-5">
      <li v-for="{ path, savedAs } in assets.conflicts" :key="path" class="wrap-anywhere">
        <NuxtLink
          :to="qaAssetLink(projectId, { path })"
          class="font-mono text-xs text-primary hover:underline"
          >{{ path }}</NuxtLink
        ><template v-if="savedAs"
          >, saved as
          <NuxtLink
            :to="savedLink(savedAs)"
            class="font-mono text-xs text-primary hover:underline"
            >{{ savedAs }}</NuxtLink
          ></template
        ><template v-else>, which the agent had deleted</template>
      </li>
    </ul>
    <p v-if="assets.conflictsTotal > assets.conflicts.length">
      And {{ assets.conflictsTotal - assets.conflicts.length }} more.
    </p>
  </div>
  <div v-if="assets.skippedTotal > 0" class="space-y-1 rounded-md bg-warning/10 px-3 py-2 text-sm">
    <p class="font-medium">Some files of the agent are no QA Assets and were left out</p>
    <ul role="list" aria-label="Files left out" class="list-disc space-y-0.5 ps-5">
      <li v-for="{ path, reason } in assets.skipped" :key="path" class="wrap-anywhere">
        <span class="font-mono text-xs">{{ path }}</span>: {{ skipReasons[reason] ?? reason }}
      </li>
    </ul>
    <p v-if="assets.skippedTotal > assets.skipped.length">
      And {{ assets.skippedTotal - assets.skipped.length }} more.
    </p>
  </div>
</template>
