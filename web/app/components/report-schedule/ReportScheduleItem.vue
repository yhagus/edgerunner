<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'

/** One Report Schedule: when a draft is due and what came of it. */
const props = defineProps<{ schedule: ReportSchedule; toggling: boolean }>()
const emit = defineEmits<{ toggle: []; edit: []; delete: [] }>()

const { can } = useProjectPermissions()
const headingId = useId()

const mayUpdate = can('user_acceptance:update')
/** Saving makes the drafts the user's, who therefore has to be allowed to prepare them. */
const mayTakeOver = mayUpdate && can('user_acceptance:create')
const mayToggle = computed(() => (props.schedule.enabled ? mayUpdate : mayTakeOver))

const name = computed(
  () => `${props.schedule.reviewName} — ${reportTemplateLabel(props.schedule.template)}`,
)
const words = computed(() => cronText(props.schedule.cron))
const failedTime = computed(() => {
  const { lastDue } = props.schedule
  return lastDue?.outcome === 'failed' ? lastDue : undefined
})

const actions = computed(() => {
  const items: DropdownMenuItem[] = []
  if (mayTakeOver) {
    items.push({ label: 'Edit', icon: 'i-lucide-pencil', onSelect: () => emit('edit') })
  }
  items.push({
    label: 'Delete',
    icon: 'i-lucide-trash-2',
    color: 'error',
    onSelect: () => emit('delete'),
  })
  return items
})
</script>

<template>
  <li :aria-labelledby="headingId" class="space-y-3 p-4 text-sm">
    <div class="flex items-start justify-between gap-4">
      <div class="min-w-0">
        <h2 :id="headingId" class="text-base font-medium wrap-anywhere text-highlighted">
          {{ name }}
        </h2>
        <p class="wrap-anywhere text-muted">
          <template v-if="words">{{ words }}</template>
          <code v-else>{{ schedule.cron }}</code>
          in {{ schedule.timeZone }}
        </p>
      </div>
      <div class="flex shrink-0 items-center gap-2">
        <USwitch
          :model-value="schedule.enabled"
          :disabled="!mayToggle"
          :loading="toggling"
          :aria-label="`Prepare ${name} on schedule`"
          @update:model-value="emit('toggle')"
        />
        <UDropdownMenu v-if="mayUpdate" :items="actions" :content="{ align: 'end' }">
          <UButton
            icon="i-lucide-ellipsis"
            color="neutral"
            variant="ghost"
            :aria-label="`Actions for ${name}`"
          />
        </UDropdownMenu>
      </div>
    </div>

    <dl class="grid gap-x-6 gap-y-3 sm:grid-cols-3">
      <div>
        <dt class="text-xs text-muted">Next draft</dt>
        <dd>
          <NuxtTime
            v-if="schedule.nextRunAt"
            :datetime="schedule.nextRunAt"
            weekday="short"
            day="numeric"
            month="short"
            hour="2-digit"
            minute="2-digit"
            hour-cycle="h23"
            :time-zone="schedule.timeZone"
          />
          <template v-else-if="schedule.suspension">None while it is suspended</template>
          <template v-else>None while it is switched off</template>
        </dd>
      </div>
      <div>
        <dt class="text-xs text-muted">Latest draft</dt>
        <dd>
          <ULink
            v-if="schedule.latestReportId"
            :to="reportLink(schedule.projectId, schedule.latestReportId)"
            class="text-highlighted underline hover:no-underline"
          >
            Open the latest draft
          </ULink>
          <template v-else>None yet</template>
        </dd>
      </div>
      <div>
        <dt class="text-xs text-muted">Prepared for</dt>
        <dd class="wrap-anywhere">{{ schedule.owner?.name ?? deletedUserName }}</dd>
      </div>
    </dl>

    <UAlert
      v-if="schedule.suspension"
      color="warning"
      variant="subtle"
      icon="i-lucide-calendar-off"
      :title="`Suspended: ${schedule.suspension.message}`"
      :ui="{ title: 'text-highlighted' }"
    />

    <p v-if="failedTime" class="flex items-start gap-1.5">
      <UIcon name="i-lucide-triangle-alert" class="mt-0.5 shrink-0 text-warning" />
      <span>
        No draft at
        <NuxtTime
          :datetime="failedTime.dueAt"
          day="numeric"
          month="short"
          hour="2-digit"
          minute="2-digit"
          hour-cycle="h23"
          :time-zone="schedule.timeZone"
        />. {{ failedTime.message }}
      </span>
    </p>
  </li>
</template>
