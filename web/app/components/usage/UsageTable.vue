<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

/** The usage of each group. A group leads to its own usage by the next narrower grouping. */
const props = defineProps<{
  grouping: UsageGrouping
  groups: UsageGroup[]
  totals: UsageTotals
  projects: UsageGroup[]
  isLoading: boolean
}>()

const route = useRoute()
const { can } = usePermissions()

const right = 'text-end tabular-nums'
const column = (id: string, header: string, shown = ''): TableColumn<UsageGroup> => ({
  id,
  header,
  meta: { class: { th: `text-end ${shown}`, td: `${right} ${shown}` } },
})
const columns = computed((): TableColumn<UsageGroup>[] => [
  {
    id: 'name',
    header: usageGroupings[props.grouping].label,
    meta: { class: { td: 'w-full whitespace-normal' } },
  },
  column('turns', 'Turns', 'hidden sm:table-cell'),
  column('input', 'Input', 'hidden xl:table-cell'),
  column('output', 'Output', 'hidden xl:table-cell'),
  column('cacheWrites', 'Cache writes', 'hidden xl:table-cell'),
  column('cacheReads', 'Cache reads', 'hidden xl:table-cell'),
  column('tokens', 'All tokens'),
  column('duration', 'Duration', 'hidden md:table-cell'),
  column('cost', 'Cost'),
])

const nextStep = computed(
  () =>
    ({
      project: 'Choose a Project to see its users.',
      user: 'Choose a user to see their Chat Threads.',
      chat_thread: can('chat_threads:read') ? 'Choose a Chat Thread to open it.' : '',
    })[props.grouping],
)

/** Where a group leads: to a narrower grouping, or at last to the Chat Thread itself. */
function linkOf({ id, deleted, projectId }: UsageGroup) {
  if (!id) return undefined
  const { page: _firstPageAgain, ...query } = route.query
  if (props.grouping === 'project') return { query: { ...query, group: 'user', project: id } }
  if (props.grouping === 'user') return { query: { ...query, group: 'chat_thread', user: id } }
  return deleted || !can('chat_threads:read') ? undefined : chatThreadLink(projectId, id)
}

function projectName(id: string): string {
  const project = props.projects.find((candidate) => candidate.id === id)
  return usageGroupName('project', project ?? { id, name: '', deleted: false })
}

function shareOfTokens({ totals }: UsageGroup): string {
  return `${(100 * totals.totalTokens) / Math.max(props.totals.totalTokens, 1)}%`
}
</script>

<template>
  <div class="space-y-2">
    <p v-if="nextStep" class="text-sm text-muted">{{ nextStep }}</p>
    <UTable
      :data="groups"
      :columns="columns"
      :loading="isLoading"
      :get-row-id="(group) => group.id"
      :caption="`Usage by ${usageGroupings[grouping].label}`"
      :ui="{ td: 'align-top' }"
      class="rounded-md border border-default"
    >
      <template #name-cell="{ row: { original: group } }">
        <ULink
          v-if="linkOf(group)"
          :to="linkOf(group)"
          class="font-medium wrap-anywhere text-highlighted hover:underline"
          :class="{ italic: group.deleted }"
        >
          {{ usageGroupName(grouping, group) }}
        </ULink>
        <span v-else class="font-medium wrap-anywhere" :class="{ italic: group.deleted }">
          {{ usageGroupName(grouping, group) }}
        </span>
        <p v-if="group.projectId" class="wrap-anywhere text-muted">
          in {{ projectName(group.projectId) }}
        </p>
        <p class="text-muted md:hidden">
          <span class="sm:hidden">{{ turnsText(group.totals.turns) }} · </span
          >{{ durationText(group.totals.durationMs) }}
        </p>
      </template>
      <template #turns-cell="{ row: { original: group } }">
        {{ numberText(group.totals.turns) }}
      </template>
      <template #input-cell="{ row: { original: group } }">
        {{ tokensText(group.totals, 'inputTokens') }}
      </template>
      <template #output-cell="{ row: { original: group } }">
        {{ tokensText(group.totals, 'outputTokens') }}
      </template>
      <template #cacheWrites-cell="{ row: { original: group } }">
        {{ tokensText(group.totals, 'cacheCreationTokens') }}
      </template>
      <template #cacheReads-cell="{ row: { original: group } }">
        {{ tokensText(group.totals, 'cacheReadTokens') }}
      </template>
      <template #tokens-cell="{ row: { original: group } }">
        {{ tokensText(group.totals, 'totalTokens') }}
        <!-- The share of all tokens, which the numbers say too. -->
        <div aria-hidden="true" class="mt-1 ms-auto h-1 w-20 rounded-full bg-elevated">
          <div class="h-full rounded-full bg-primary" :style="{ width: shareOfTokens(group) }" />
        </div>
        <p
          v-if="group.totals.unreportedTurns > 0 && !hasUnknownTokens(group.totals)"
          class="mt-1 text-xs text-muted max-sm:whitespace-normal"
        >
          + {{ turnsText(group.totals.unreportedTurns) }} not reported
        </p>
      </template>
      <template #duration-cell="{ row: { original: group } }">
        {{ durationText(group.totals.durationMs) }}
      </template>
      <template #cost-cell="{ row: { original: group } }">
        {{ costText(group.totals.cost) }}
        <p
          v-if="group.totals.cost && group.totals.unknownCostTurns > 0"
          class="text-xs text-muted max-sm:whitespace-normal"
        >
          + {{ turnsText(group.totals.unknownCostTurns) }} unknown
        </p>
      </template>
    </UTable>
  </div>
</template>
