<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

/** The drafts of a Project, or of the review in the address, latest figures first. */
const pageSize = 20

const route = useRoute()
const { can } = useProjectPermissions()
const { listReports, projectId } = useAcceptanceReports()
const { listReviews } = useAcceptanceReviews()

const page = computed(() => queryPage(route.query))
const reviewId = computed(() => queryText(route.query.reviewId))
const { data, error, status, refresh } = useAsyncData(
  `acceptance-reports-${projectId}`,
  () => listReports({ reviewId: reviewId.value, page: page.value, limit: pageSize }),
  { watch: [page, reviewId] },
)
// Names the review of each draft, which the list of drafts does not carry.
const { data: reviews } = useAsyncData(`report-review-names-${projectId}`, () =>
  listReviews({ page: 1, limit: 100 }),
)
const reviewName = (id: string) =>
  reviews.value?.items.find((review) => review.id === id)?.name ?? 'Open review'

const columns: TableColumn<AcceptanceReport>[] = [
  { accessorKey: 'title', header: 'Report', meta: { class: { td: 'w-full whitespace-normal' } } },
  { accessorKey: 'type', header: 'Type' },
  { accessorKey: 'template', header: 'Audience' },
  { accessorKey: 'language', header: 'Language' },
  { accessorKey: 'reviewId', header: 'Review' },
  { accessorKey: 'effectiveAt', header: 'Figures of' },
]
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <p class="text-sm text-muted">Private drafts. Nothing here is published or shared.</p>
      <div class="flex flex-wrap gap-2">
        <UButton
          label="Issued editions"
          icon="i-lucide-file-check"
          color="neutral"
          variant="outline"
          :to="editionsLink(projectId, reviewId)"
        />
        <UButton
          label="Report schedules"
          icon="i-lucide-calendar-clock"
          color="neutral"
          variant="outline"
          :to="reportSchedulesLink(projectId)"
        />
        <template v-if="can('user_acceptance:create')">
          <UButton
            v-for="(entry, type) in reportTypes"
            :key="type"
            :label="`Prepare ${entry.label}`"
            icon="i-lucide-file-plus"
            :to="newReportLink(projectId, { reviewId, type })"
          />
        </template>
      </div>
    </div>
    <UButton
      v-if="reviewId"
      label="Show the drafts of all reviews"
      color="neutral"
      variant="link"
      class="-ml-2.5"
      :to="reportsLink(projectId)"
    />

    <RequestError
      v-if="error"
      title="The reports could not load"
      :error="error"
      @retry="refresh()"
    />
    <template v-else>
      <UTable
        :data="data?.items ?? []"
        :columns="columns"
        :loading="status === 'pending' && !data"
        :get-row-id="(report) => report.id"
        caption="Report drafts"
        :ui="{ td: 'align-top' }"
        class="rounded-md border border-default"
      >
        <template #loading>Loading reports…</template>
        <template #empty>
          <UEmpty
            variant="naked"
            icon="i-lucide-file-text"
            title="No report drafts yet"
            description="Prepare a Progress Report or an Acceptance Report of a confirmed review."
          />
        </template>
        <template #title-cell="{ row: { original: report } }">
          <ULink
            :to="reportLink(projectId, report.id)"
            class="font-medium wrap-anywhere text-highlighted hover:underline"
          >
            {{ report.title }}
          </ULink>
        </template>
        <template #type-cell="{ row: { original: report } }">
          {{ reportTypeLabel(report.type) }}
        </template>
        <template #template-cell="{ row: { original: report } }">
          {{ reportTemplateLabel(report.template) }}
        </template>
        <template #language-cell="{ row: { original: report } }">
          {{ reportLanguageLabel(report.language) }}
        </template>
        <template #reviewId-cell="{ row: { original: report } }">
          <ULink :to="reviewLink(projectId, report.reviewId)" class="underline">
            {{ reviewName(report.reviewId) }}
          </ULink>
        </template>
        <template #effectiveAt-cell="{ row: { original: report } }">
          <NuxtTime :datetime="report.effectiveAt" date-style="medium" time-style="short" />
        </template>
      </UTable>

      <div v-if="data && data.total > pageSize" class="flex items-center justify-between gap-4">
        <p class="text-sm text-muted">{{ data.total }} reports</p>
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
