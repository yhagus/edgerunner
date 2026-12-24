<script setup lang="ts">
import { apiErrorOf } from '~/api/api-error'

/** Asks before undoing a commit, then opens the commit that undid it. */
const props = defineProps<{ commit?: QaAssetCommit }>()
const open = defineModel<boolean>('open', { required: true })

const toast = useToast()
const { linkTo, revertCommit } = useQaAssets()

async function revert() {
  if (!props.commit) return
  const { sha } = await revertCommit(props.commit.sha)
  toast.add({ title: `Reverted ${shortSha(props.commit.sha)}`, color: 'success' })
  await navigateTo(linkTo({ view: 'commit', commit: sha }))
}

/** The files that later commits changed in the same places. */
function conflictingPaths(error: unknown): string[] {
  const failure = apiErrorOf(error)
  if (failure?.code !== 'QA_ASSET_REVERT_CONFLICT') return []
  return failure.fields.map(({ field }) => field)
}
</script>

<template>
  <ConfirmModal
    v-model:open="open"
    :title="`Revert “${commit ? commitSubject(commit) : ''}”?`"
    description="A new commit undoes everything that this one changed. Later changes in other places stay. You can revert the new commit too, if you change your mind."
    confirm-label="Revert"
    :error-messages="qaAssetErrors"
    :action="revert"
  >
    <template #failure-details="{ error }">
      <ul
        v-if="conflictingPaths(error).length > 0"
        role="list"
        aria-label="Files that keep this change from being reverted"
        class="mt-3 max-h-48 space-y-1 overflow-y-auto font-mono text-xs"
      >
        <li v-for="path in conflictingPaths(error)" :key="path">
          <NuxtLink
            :to="linkTo({ view: 'commits', path })"
            class="wrap-anywhere text-primary hover:underline"
            @click="open = false"
            >{{ path }}</NuxtLink
          >
        </li>
      </ul>
    </template>
  </ConfirmModal>
</template>
