<script setup lang="ts">
/** The branch that a Target Environment stands for in one Tracked Repository. */
defineProps<{ projectId: string; mapping: BranchMapping; saving: boolean }>()
const emit = defineEmits<{ choose: [branch: string]; followDefault: [] }>()

const { can, askOwner } = useProjectPermissions()
const mayMap = computed(() => can('target_environments:update'))
const headingId = useId()
</script>

<template>
  <li :aria-labelledby="headingId" class="space-y-2 p-4">
    <div class="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
      <div class="min-w-0 space-y-1">
        <h4 :id="headingId" class="font-medium wrap-anywhere text-highlighted">
          {{ mapping.repositoryName }}
        </h4>
        <p class="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-muted">
          <span>{{ isMapped(mapping) ? 'Environment default' : 'Uses repository default' }}</span>
          <span v-if="mapping.commit" class="font-mono text-xs" :title="mapping.commit">
            {{ shortSha(mapping.commit) }}
          </span>
          <UBadge
            v-if="mapping.status === 'missing'"
            label="Branch missing"
            icon="i-lucide-circle-alert"
            color="error"
            variant="subtle"
          />
          <UBadge
            v-else-if="mapping.status === 'not_synced'"
            label="Not synced yet"
            icon="i-lucide-circle-dashed"
            color="neutral"
            variant="subtle"
          />
        </p>
      </div>
      <BranchMappingPicker
        v-if="mayMap"
        :project-id="projectId"
        :mapping="mapping"
        :saving="saving"
        class="w-full sm:w-72"
        @choose="(branch) => emit('choose', branch)"
        @follow-default="emit('followDefault')"
      />
      <p v-else class="font-mono text-xs leading-5 break-all">
        {{ mapping.branch || 'Default branch' }}
      </p>
    </div>
    <p v-if="mapping.status === 'missing'" class="max-w-prose text-sm text-muted">
      The last sync found no branch with this name: it was deleted, or nobody has pushed it yet. The
      agent cannot read this code for this Target Environment until the branch is back or another
      one is mapped. <template v-if="!mayMap">{{ askOwner('map another one') }}</template>
    </p>
    <p v-else-if="mapping.status === 'not_synced'" class="max-w-prose text-sm text-muted">
      The agent can read this code after the first successful sync, see
      <ULink :to="`/projects/${projectId}/tracked-repositories`" class="underline">
        Remote Repository</ULink
      >.
    </p>
  </li>
</template>
