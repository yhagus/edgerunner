<script setup lang="ts">
/** Chooses the period, the grouping and whose usage counts. The query of the page holds the choices. */
const props = defineProps<{ view: UsageView; projects: UsageGroup[]; users: UsageGroup[] }>()

const { change, latest } = useQueryChanges()

/** USelect takes no empty value. */
const anyValue = 'any'
const customPeriod = 'custom'
/** Skips the years that a half-typed date has, such as 0020. */
const earliestDay = '2020-01-01'

const periodItems = [
  ...Object.entries(usagePeriods).map(([value, label]) => ({ value, label })),
  { value: customPeriod, label: 'Own dates' },
]
const groupingItems = Object.entries(usageGroupings).map(([value, { label }]) => ({
  value,
  label,
}))

const projectItems = computed(() =>
  filterItems('project', 'All Projects', props.projects, props.view.projectId),
)
const userItems = computed(() => filterItems('user', 'All users', props.users, props.view.userId))

function filterItems(
  grouping: UsageGrouping,
  anyLabel: string,
  groups: UsageGroup[],
  chosenId?: string,
) {
  const items = groups
    .filter(({ id }) => id !== '')
    .map((group) => ({ value: group.id, label: usageGroupName(grouping, group) }))
  if (chosenId && !items.some(({ value }) => value === chosenId)) {
    const label = usageGroupName(grouping, { id: chosenId, name: '', deleted: false })
    items.unshift({ value: chosenId, label })
  }
  return [{ value: anyValue, label: anyLabel }, ...items]
}

function chosenLabel(items: { value: string; label: string }[], id = anyValue): string {
  return items.find(({ value }) => value === id)?.label ?? ''
}

function handlePeriod(period: string) {
  if (period !== customPeriod) {
    void change({ period, from: undefined, to: undefined })
    return
  }
  const { firstDay, lastDay } = usageDays(usagePeriodOf(latest()), new Date())
  void change({ period: undefined, from: firstDay, to: lastDay })
}

function handleFirstDay(from: string) {
  const period = usagePeriodOf(latest())
  if (period.preset !== undefined || from < earliestDay) return
  const { lastDay } = period
  void change({ from, to: from > lastDay ? from : lastDay })
}

function handleLastDay(to: string) {
  const period = usagePeriodOf(latest())
  if (period.preset !== undefined || to < earliestDay) return
  const { firstDay } = period
  void change({ from: to < firstDay ? to : firstDay, to })
}
</script>

<template>
  <div role="search" aria-label="Usage" class="flex min-w-0 flex-wrap items-center gap-2">
    <USelect
      :model-value="view.period.preset ?? customPeriod"
      :items="periodItems"
      icon="i-lucide-calendar"
      aria-label="Period"
      class="w-full sm:w-40"
      @update:model-value="handlePeriod"
    />
    <template v-if="view.period.preset === undefined">
      <UInput
        type="date"
        :model-value="view.period.firstDay"
        :min="earliestDay"
        aria-label="First day"
        class="min-w-0 flex-1 basis-32 sm:max-w-36"
        @update:model-value="(day) => handleFirstDay(String(day))"
      />
      <UInput
        type="date"
        :model-value="view.period.lastDay"
        :min="earliestDay"
        aria-label="Last day"
        class="min-w-0 flex-1 basis-32 sm:max-w-36"
        @update:model-value="(day) => handleLastDay(String(day))"
      />
    </template>
    <USelectMenu
      :model-value="view.projectId ?? anyValue"
      :items="projectItems"
      value-key="value"
      :aria-label="`Project: ${chosenLabel(projectItems, view.projectId)}`"
      :search-input="{ placeholder: 'Find a Project' }"
      class="min-w-0 flex-1 basis-36 sm:max-w-48"
      @update:model-value="(id) => void change({ project: id === anyValue ? undefined : id })"
    />
    <USelectMenu
      :model-value="view.userId ?? anyValue"
      :items="userItems"
      value-key="value"
      :aria-label="`User: ${chosenLabel(userItems, view.userId)}`"
      :search-input="{ placeholder: 'Find a user' }"
      class="min-w-0 flex-1 basis-36 sm:max-w-48"
      @update:model-value="(id) => void change({ user: id === anyValue ? undefined : id })"
    />
    <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
      <span id="usage-grouping" class="text-sm text-muted">Group by</span>
      <URadioGroup
        :model-value="view.grouping"
        :items="groupingItems"
        orientation="horizontal"
        aria-labelledby="usage-grouping"
        :ui="{ fieldset: 'gap-x-3' }"
        @update:model-value="(group) => void change({ group })"
      />
    </div>
  </div>
</template>
