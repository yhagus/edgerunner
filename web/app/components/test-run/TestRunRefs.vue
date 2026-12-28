<script setup lang="ts">
/** The ref of each Tracked Repository at the launch of a Test Run, also those without a commit. */
const props = defineProps<{ run: Pick<TestRun, 'projectId' | 'refs'> }>()

type Ref = TestRun['refs'][number]

const { can } = useProjectPermissions()
const headingId = useId()

const sources: Record<string, string> = {
  override: 'chosen for this run',
  mapping: 'Branch Mapping',
  default_branch: 'default branch',
}

function nameOf({ ref: name, source }: Ref): string {
  const label = name ? refLabel(name) : 'Unknown ref'
  return sources[source] ? `${label}, ${sources[source]}` : label
}

function problemOf({ status }: Ref): string | undefined {
  if (status === 'resolved') return undefined
  return status === 'missing'
    ? 'Not found in the synced code, so its commit is unknown'
    : 'Not synced at the launch, so its commit is unknown'
}
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-2">
    <h3 :id="headingId" class="text-xs text-muted">Code under test, at the launch</h3>
    <p v-if="run.refs.length === 0">This Project had no Tracked Repository.</p>
    <ul v-else role="list" :aria-labelledby="headingId" class="space-y-2">
      <li v-for="item in props.run.refs" :key="item.repositoryId" :aria-label="item.repositoryName">
        <p class="font-medium wrap-anywhere text-highlighted">{{ item.repositoryName }}</p>
        <p class="wrap-anywhere text-muted">{{ nameOf(item) }}</p>
        <p v-if="problemOf(item)" class="flex items-start gap-1.5">
          <UIcon name="i-lucide-circle-alert" class="mt-0.5 size-4 shrink-0 text-warning" />
          {{ problemOf(item) }}
        </p>
        <ULink
          v-else-if="can('tracked_repositories:read')"
          :to="explorerLink(run.projectId, item.repositoryId, { ref: item.commit })"
          class="font-mono text-xs hover:underline"
          >{{ shortSha(item.commit) }}</ULink
        >
        <code v-else class="text-xs">{{ shortSha(item.commit) }}</code>
      </li>
    </ul>
  </section>
</template>
