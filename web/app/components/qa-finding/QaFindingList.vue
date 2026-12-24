<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

/** The QA Findings of a Project, latest first. */
const pageSize = 20

const route = useRoute()
const { can } = usePermissions()
const { listFindings, projectId } = useQaFindings()

// The URL holds the filters and page, so that a reload or link restores them.
const page = computed(() => Math.max(1, Math.trunc(Number(route.query.page)) || 1))
const filter = computed((): QaFindingFilter => {
  const { severity, status, search } = route.query
  return {
    severity: isQaFindingSeverity(severity) ? severity : undefined,
    status: isQaFindingStatus(status) ? status : undefined,
    search: typeof search === 'string' && search ? search : undefined,
  }
})
const isFiltered = computed(() => Object.values(filter.value).some(Boolean))

const { data, error, status, refresh } = useAsyncData(
  `qa-findings-${projectId}`,
  () => listFindings({ ...filter.value, page: page.value, limit: pageSize }),
  { watch: [filter, page] },
)

const wideOnly = { class: { th: 'hidden md:table-cell', td: 'hidden md:table-cell' } }
const columns: TableColumn<QaFindingSummary>[] = [
  { accessorKey: 'severity', header: 'Severity' },
  {
    accessorKey: 'title',
    header: 'QA Finding',
    meta: { class: { td: 'w-full whitespace-normal' } },
  },
  { accessorKey: 'status', header: 'Status', meta: wideOnly },
  { id: 'links', header: 'Linked', meta: wideOnly },
  { accessorKey: 'createdAt', header: 'Created', meta: wideOnly },
]

/** Says what a finding is linked to: "1 code reference, 2 artifacts". */
function linksOf(finding: QaFindingSummary): string {
  const { codeReferenceCount: references, artifactCount: artifacts, testRunId } = finding
  const parts = [
    references > 0 && `${references} code ${references === 1 ? 'reference' : 'references'}`,
    testRunId && 'Test Run',
    artifacts > 0 && `${artifacts} ${artifacts === 1 ? 'artifact' : 'artifacts'}`,
  ]
  return parts.filter(Boolean).join(', ') || '–'
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-end justify-between gap-2">
      <QaFindingFilters :filter="filter" />
      <UButton
        v-if="can('qa_findings:create')"
        label="New QA Finding"
        icon="i-lucide-plus"
        :to="newQaFindingLink(projectId)"
      />
    </div>

    <RequestError
      v-if="error"
      title="The QA Findings could not load"
      :error="error"
      @retry="refresh()"
    />
    <template v-else>
      <UTable
        :data="data?.items ?? []"
        :columns="columns"
        :loading="status === 'pending' && !data"
        :get-row-id="(finding) => finding.id"
        caption="QA Findings"
        :ui="{ td: 'align-top' }"
        class="rounded-md border border-default"
      >
        <template #loading>Loading QA Findings…</template>
        <template #empty>
          <UEmpty
            v-if="isFiltered"
            variant="naked"
            icon="i-lucide-filter-x"
            title="No QA Finding matches"
            :actions="[
              {
                label: 'Show all QA Findings',
                color: 'neutral',
                variant: 'outline',
                to: qaFindingsLink(projectId),
              },
            ]"
          />
          <UEmpty
            v-else
            variant="naked"
            icon="i-lucide-bug"
            title="No QA Findings yet"
            description="A QA Finding records a defect with the steps, code and Test Run that show it. The agent can draft them in a Chat Thread."
          />
        </template>
        <template #severity-cell="{ row: { original: finding } }">
          <QaFindingBadge :severity="finding.severity" />
        </template>
        <template #title-cell="{ row: { original: finding } }">
          <ULink
            :to="qaFindingLink(projectId, finding.id)"
            class="font-medium wrap-anywhere text-highlighted hover:underline"
          >
            {{ finding.title }}
          </ULink>
          <p v-if="finding.environmentName" class="wrap-anywhere text-muted">
            on {{ finding.environmentName }}
          </p>
          <p v-if="isAgentDraft(finding)" class="flex items-center gap-1 text-muted">
            <UIcon name="i-lucide-bot" class="size-4 shrink-0" />
            Drafted by the agent, not reviewed
          </p>
          <p class="mt-1 flex flex-wrap items-center gap-2 text-muted md:hidden">
            <QaFindingBadge :status="finding.status" />
            <NuxtTime :datetime="finding.createdAt" relative numeric="auto" title />
          </p>
        </template>
        <template #status-cell="{ row: { original: finding } }">
          <QaFindingBadge :status="finding.status" />
        </template>
        <template #links-cell="{ row: { original: finding } }">{{ linksOf(finding) }}</template>
        <template #createdAt-cell="{ row: { original: finding } }">
          <NuxtTime :datetime="finding.createdAt" relative numeric="auto" title />
          <span class="block text-muted">{{ qaFindingAuthor(finding) }}</span>
        </template>
      </UTable>

      <div v-if="data && data.total > pageSize" class="flex items-center justify-between gap-4">
        <p class="text-sm text-muted">{{ data.total }} QA Findings</p>
        <UPagination
          :page="page"
          :total="data.total"
          :items-per-page="pageSize"
          :to="(target) => ({ query: { ...route.query, page: target } })"
        />
      </div>
    </template>
  </div>
</template>
