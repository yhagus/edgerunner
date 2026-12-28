<script setup lang="ts">
/** Where a QA Finding was found, and the Test Run and Test Artifacts that show it. */
const props = defineProps<{ finding: QaFinding }>()

const { can } = useProjectPermissions()

const urls = computed(() => {
  const { environment } = props.finding
  if (!environment) return []
  return [
    { term: 'Web base URL', url: environment.webBaseUrl },
    { term: 'API base URL', url: environment.apiBaseUrl },
  ].filter(({ url }) => url)
})
const runStatus = computed(() => ({
  status: props.finding.testRun?.status ?? '',
  cancelRequestedAt: null,
}))
</script>

<template>
  <aside aria-label="Details" class="space-y-5 rounded-md border border-default p-4 text-sm">
    <dl class="space-y-3">
      <div>
        <dt class="text-xs text-muted">Target Environment</dt>
        <dd v-if="!finding.environment" class="text-muted">Not known</dd>
        <dd v-else class="wrap-anywhere">
          <ULink
            v-if="finding.environment.id && can('target_environments:read')"
            :to="`/projects/${finding.projectId}/environments/${finding.environment.id}`"
            class="text-highlighted hover:underline"
          >
            {{ finding.environment.name }}
          </ULink>
          <template v-else>
            {{ finding.environment.name }}
            <span v-if="!finding.environment.id" class="text-muted">(deleted)</span>
          </template>
        </dd>
      </div>
      <div v-for="{ term, url } in urls" :key="term">
        <dt class="text-xs text-muted">{{ term }}</dt>
        <dd class="break-all">{{ url }}</dd>
      </div>
      <div v-if="finding.updatedAt !== finding.createdAt">
        <dt class="text-xs text-muted">Last changed</dt>
        <dd><NuxtTime :datetime="finding.updatedAt" relative numeric="auto" title /></dd>
      </div>
      <div v-if="finding.testRun">
        <dt class="text-xs text-muted">Test Run</dt>
        <dd class="space-y-1">
          <p class="wrap-anywhere">
            <ULink
              v-if="finding.testRun.available && can('test_runs:read')"
              :to="testRunLink(finding.projectId, finding.testRun.id)"
              class="text-highlighted hover:underline"
              >{{ qaFindingTestRunLabel(finding.testRun) }}</ULink
            >
            <template v-else>{{ qaFindingTestRunLabel(finding.testRun) }}</template>
          </p>
          <TestRunStatusBadge :run="runStatus" />
          <p v-if="!finding.testRun.available" class="flex items-start gap-1.5">
            <UIcon name="i-lucide-circle-alert" class="mt-0.5 size-4 shrink-0 text-warning" />
            This Test Run no longer exists.
          </p>
        </dd>
      </div>
    </dl>
    <QaFindingArtifacts v-if="finding.testRun && finding.artifacts.length > 0" :finding="finding" />
  </aside>
</template>
