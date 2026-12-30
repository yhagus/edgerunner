<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

/** The Acceptance Reviews of a Project, by Delivery Sequence and Delivery Order. */
const pageSize = 20

const route = useRoute()
const { can } = useProjectPermissions()
const { listReviews, projectId } = useAcceptanceReviews()

const page = computed(() => queryPage(route.query))
const { data, error, status, refresh } = useAsyncData(
  `acceptance-reviews-${projectId}`,
  () => listReviews({ page: page.value, limit: pageSize }),
  { watch: [page] },
)

const columns: TableColumn<AcceptanceReviewSummary>[] = [
  { accessorKey: 'name', header: 'Review', meta: { class: { td: 'w-full whitespace-normal' } } },
  { accessorKey: 'releaseVersion', header: 'Version' },
  { accessorKey: 'phase', header: 'Phase' },
  { accessorKey: 'deliveryOrder', header: 'Delivery Order' },
  { accessorKey: 'requirementCount', header: 'Requirements' },
  { accessorKey: 'status', header: 'Status' },
]
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap justify-end gap-2">
      <AcceptanceImportPrepareButton />
      <UButton
        v-if="can('user_acceptance:create')"
        label="New review"
        icon="i-lucide-plus"
        :to="`${reviewsLink(projectId)}/new`"
      />
    </div>

    <RequestError
      v-if="error"
      title="The Acceptance Reviews could not load"
      :error="error"
      @retry="refresh()"
    />
    <template v-else>
      <UTable
        :data="data?.items ?? []"
        :columns="columns"
        :loading="status === 'pending' && !data"
        :get-row-id="(review) => review.id"
        caption="Acceptance Reviews"
        :ui="{ td: 'align-top' }"
        class="rounded-md border border-default"
      >
        <template #loading>Loading Acceptance Reviews…</template>
        <template #empty>
          <UEmpty
            variant="naked"
            icon="i-lucide-clipboard-check"
            title="No Acceptance Reviews yet"
            description="A review agrees what a delivery has to do for the business, and records whether it does."
          />
        </template>
        <template #name-cell="{ row: { original: review } }">
          <ULink
            :to="reviewLink(projectId, review.id)"
            class="font-medium wrap-anywhere text-highlighted hover:underline"
          >
            {{ review.name }}
          </ULink>
        </template>
        <template #deliveryOrder-cell="{ row: { original: review } }">
          {{ deliveryText(review) }}
        </template>
        <template #status-cell="{ row: { original: review } }">
          <AcceptanceReviewStatus :status="review.status" :completed-at="review.completedAt" />
        </template>
      </UTable>

      <div v-if="data && data.total > pageSize" class="flex items-center justify-between gap-4">
        <p class="text-sm text-muted">{{ data.total }} Acceptance Reviews</p>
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
