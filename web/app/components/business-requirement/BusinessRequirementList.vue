<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

/** The requirement library of a Project, by Business Area and Requirement Reference. */
const pageSize = 20

const route = useRoute()
const { can } = useProjectPermissions()
const { listRequirements, projectId } = useBusinessRequirements()
const { data: areas, error: areasError, refresh: refreshAreas } = useBusinessAreas()

// The URL holds the filters and page, so that a reload or link restores them.
const page = computed(() => queryPage(route.query))
const filter = computed((): RequirementFilter => {
  const { area, priority, search } = route.query
  return {
    businessAreaId: queryText(area),
    priority: isBusinessPriority(priority) ? priority : undefined,
    search: queryText(search),
  }
})
const isFiltered = computed(() => Object.values(filter.value).some(Boolean))
const hasAreas = computed(() => Boolean(areas.value?.length))

const { data, error, status, refresh } = useAsyncData(
  `business-requirements-${projectId}`,
  () => listRequirements({ ...filter.value, page: page.value, limit: pageSize }),
  { watch: [filter, page] },
)

const wideOnly = { class: { th: 'hidden md:table-cell', td: 'hidden md:table-cell' } }
const columns: TableColumn<BusinessRequirement>[] = [
  { accessorKey: 'reference', header: 'Reference' },
  {
    accessorKey: 'title',
    header: 'Business Requirement',
    meta: { class: { td: 'w-full whitespace-normal' } },
  },
  { accessorKey: 'priority', header: 'Priority' },
  { accessorKey: 'businessAreaName', header: 'Business Area', meta: wideOnly },
]

/** A renamed area also renames what the rows show. */
async function handleAreaSaved() {
  await Promise.all([refreshAreas(), refresh()])
}
</script>

<template>
  <div class="grid items-start gap-4 lg:grid-cols-[14rem_minmax(0,1fr)]">
    <RequestError
      v-if="areasError"
      title="The Business Areas could not load"
      :error="areasError"
      @retry="refreshAreas()"
    />
    <BusinessAreaList
      v-else
      :areas="areas ?? []"
      :selected-id="filter.businessAreaId"
      @saved="handleAreaSaved"
    />

    <div class="min-w-0 space-y-4">
      <div class="flex flex-wrap items-end justify-between gap-2">
        <BusinessRequirementFilters :filter="filter" />
        <UButton
          v-if="hasAreas && can('user_acceptance:create')"
          label="New requirement"
          icon="i-lucide-plus"
          :to="newRequirementLink(projectId, filter.businessAreaId)"
        />
      </div>

      <RequestError
        v-if="error"
        title="The Business Requirements could not load"
        :error="error"
        @retry="refresh()"
      />
      <template v-else>
        <UTable
          :data="data?.items ?? []"
          :columns="columns"
          :loading="status === 'pending' && !data"
          :get-row-id="(requirement) => requirement.id"
          caption="Business Requirements"
          :ui="{ td: 'align-top' }"
          class="rounded-md border border-default"
        >
          <template #loading>Loading Business Requirements…</template>
          <template #empty>
            <UEmpty
              v-if="isFiltered"
              variant="naked"
              icon="i-lucide-filter-x"
              title="No Business Requirement matches"
              :actions="[
                {
                  label: 'Show all requirements',
                  color: 'neutral',
                  variant: 'outline',
                  to: requirementsLink(projectId),
                },
              ]"
            />
            <UEmpty
              v-else
              variant="naked"
              icon="i-lucide-clipboard-check"
              title="No Business Requirements yet"
              description="A Business Requirement is an outcome the business needs. Add a Business Area, then describe what it needs and how to tell that it is met."
            />
          </template>
          <template #reference-cell="{ row: { original: requirement } }">
            <span class="block w-max max-w-48 font-mono wrap-anywhere whitespace-normal">
              {{ requirement.reference }}
            </span>
          </template>
          <template #title-cell="{ row: { original: requirement } }">
            <ULink
              :to="requirementLink(projectId, requirement.id)"
              class="block min-w-40 font-medium wrap-anywhere text-highlighted hover:underline"
            >
              {{ requirement.title }}
            </ULink>
            <BusinessRequirementOrigin :source="requirement.source" :basis="requirement.basis" />
            <p class="wrap-anywhere text-muted md:hidden">{{ requirement.businessAreaName }}</p>
          </template>
          <template #businessAreaName-cell="{ row: { original: requirement } }">
            <p class="min-w-32 wrap-break-word whitespace-normal">
              {{ requirement.businessAreaName }}
            </p>
          </template>
          <template #priority-cell="{ row: { original: requirement } }">
            <BusinessRequirementPriority :priority="requirement.priority" />
          </template>
        </UTable>

        <div v-if="data && data.total > pageSize" class="flex items-center justify-between gap-4">
          <p class="text-sm text-muted">{{ data.total }} Business Requirements</p>
          <UPagination
            :page="page"
            :total="data.total"
            :items-per-page="pageSize"
            :to="(target) => ({ query: { ...route.query, page: target } })"
          />
        </div>
      </template>
    </div>
  </div>
</template>
