<script setup lang="ts">
/** What completed reviews still have outstanding, the earliest due first. */
definePageMeta({ permission: 'user_acceptance:read' })

const pageSize = 20

const route = useRoute()
const { projectId, listCommitments } = useAcceptanceCompletion()

const page = computed(() => queryPage(route.query))
const { data, error, refresh } = useAsyncData(
  `acceptance-commitments-${projectId}`,
  () => listCommitments({ page: page.value, limit: pageSize }),
  { watch: [page] },
)
</script>

<template>
  <div class="max-w-3xl space-y-4">
    <header>
      <h2 class="text-lg font-semibold text-highlighted">Commitments</h2>
      <p class="text-sm text-muted">
        Conditions attached to the decisions of completed reviews. Reading them reopens nothing.
      </p>
    </header>
    <RequestError
      v-if="error"
      title="The commitments could not load"
      :error="error"
      @retry="refresh()"
    />
    <p v-else-if="!data" role="status">Loading the commitments…</p>
    <template v-else>
      <AcceptanceReviewCommitmentList :commitments="data.items" />
      <UPagination
        v-if="data.total > pageSize"
        :page="page"
        :total="data.total"
        :items-per-page="pageSize"
        :to="(target) => ({ query: { ...route.query, page: target } })"
      />
    </template>
  </div>
</template>
