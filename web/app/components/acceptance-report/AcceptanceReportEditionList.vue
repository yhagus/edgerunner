<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

/** The issued revisions, the latest first. */
const pageSize = 20

const route = useRoute()
const { listEditions, projectId } = useAcceptanceReports()

const page = computed(() => queryPage(route.query))
const reviewId = computed(() => queryText(route.query.reviewId))
const { data, error, status, refresh } = useAsyncData(
  `acceptance-report-editions-${projectId}`,
  () => listEditions({ reviewId: reviewId.value, page: page.value, limit: pageSize }),
  { watch: [page, reviewId] },
)

const columns: TableColumn<ReportEdition>[] = [
  { id: 'edition', header: 'Revision' },
  { accessorKey: 'title', header: 'Report', meta: { class: { td: 'w-full whitespace-normal' } } },
  { accessorKey: 'reason', header: 'Reason', meta: { class: { td: 'whitespace-normal' } } },
  { accessorKey: 'issuedBy', header: 'Issued by' },
  { accessorKey: 'issuedAt', header: 'Issued on' },
]
</script>

<template>
  <div class="space-y-4">
    <UButton
      :to="reportsLink(projectId)"
      label="All reports"
      icon="i-lucide-arrow-left"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />
    <p class="text-sm text-muted">
      Revisions never change. They are private to the Project; nothing is published or shared.
    </p>

    <RequestError
      v-if="error"
      title="The revisions could not load"
      :error="error"
      @retry="refresh()"
    />
    <template v-else>
      <UTable
        :data="data?.items ?? []"
        :columns="columns"
        :loading="status === 'pending' && !data"
        :get-row-id="(edition) => edition.id"
        caption="Issued revisions"
        :ui="{ td: 'align-top' }"
        class="rounded-md border border-default"
      >
        <template #loading>Loading revisions…</template>
        <template #empty>
          <UEmpty
            variant="naked"
            icon="i-lucide-file-check"
            title="No issued revisions yet"
            description="Review a report draft and issue it to keep a revision."
          />
        </template>
        <template #edition-cell="{ row: { original: edition } }">
          <ULink
            :to="editionLink(projectId, edition.id)"
            class="font-medium text-highlighted hover:underline"
          >
            {{ editionLabel(edition) }}
          </ULink>
        </template>
        <template #title-cell="{ row: { original: edition } }">
          <p class="min-w-48 wrap-anywhere">{{ edition.title }}</p>
        </template>
        <template #reason-cell="{ row: { original: edition } }">
          <p class="min-w-48 wrap-anywhere">{{ edition.reason }}</p>
        </template>
        <template #issuedBy-cell="{ row: { original: edition } }">
          {{ edition.issuedBy.name }}
        </template>
        <template #issuedAt-cell="{ row: { original: edition } }">
          <NuxtTime :datetime="edition.issuedAt" date-style="medium" time-style="short" />
        </template>
      </UTable>

      <div v-if="data && data.total > pageSize" class="flex items-center justify-between gap-4">
        <p class="text-sm text-muted">{{ data.total }} revisions</p>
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
