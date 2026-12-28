<script setup lang="ts">
definePageMeta({
  permission: 'usage:read',
  navigation: { section: 'general', label: 'Chat Usage', icon: 'i-lucide-chart-column', order: 90 },
})

const route = useRoute()
const { view, report, choices, error, status, refresh, groupsPerPage } = useUsageReport()
</script>

<template>
  <AppPage title="Usage">
    <p class="text-sm text-muted">
      Usage includes completed, failed and cancelled turns across Chat Threads.
    </p>
    <UsageFilters :view="view" :projects="choices.projects" :users="choices.users" />

    <RequestError v-if="error" title="The usage could not load" :error="error" @retry="refresh()" />
    <div v-else-if="!report" role="status" aria-label="Loading the usage" class="space-y-3">
      <USkeleton class="h-20 w-full" />
      <USkeleton class="h-64 w-full" />
    </div>
    <UEmpty
      v-else-if="report.totals.turns === 0"
      variant="naked"
      icon="i-lucide-chart-column"
      title="No usage"
      description="No turn ended in this period with these filters."
      :actions="[
        {
          label: 'Show the usage of all time',
          color: 'neutral',
          variant: 'outline',
          to: { query: { group: view.grouping, period: 'all' } },
        },
      ]"
    />
    <template v-else>
      <UsageTotals :totals="report.totals" />
      <UsageTable
        :grouping="report.grouping"
        :groups="report.items"
        :totals="report.totals"
        :projects="choices.projects"
        :is-loading="status === 'pending'"
      />
      <div v-if="report.total > groupsPerPage" class="flex items-center justify-between gap-4">
        <p class="text-sm text-muted">{{ numberText(report.total) }} in total</p>
        <UPagination
          :page="view.page"
          :total="report.total"
          :items-per-page="groupsPerPage"
          :to="(target) => ({ query: { ...route.query, page: target } })"
        />
      </div>
    </template>
  </AppPage>
</template>
