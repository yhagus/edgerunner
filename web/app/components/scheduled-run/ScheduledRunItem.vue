<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'

/** One Scheduled Run: when it is due, what came of it and whom it tells. */
const props = defineProps<{ schedule: ScheduledRun; toggling: boolean }>()
const emit = defineEmits<{
  toggle: []
  edit: []
  delete: []
  'replace-webhook': []
  'remove-webhook': []
}>()

const { can } = useProjectPermissions()
const headingId = useId()

const mayUpdate = can('scheduled_runs:update')
/** Saving makes the Test Runs act for the user, who therefore has to be allowed to launch them. */
const mayTakeOver = mayUpdate && can('test_runs:create')
const mayToggle = computed(() => (props.schedule.enabled ? mayUpdate : mayTakeOver))

const words = computed(() => cronText(props.schedule.cron))
/** The latest time, if it created no Test Run. */
const missedTime = computed(() => {
  const { lastDue } = props.schedule
  return lastDue && lastDue.outcome !== 'launched' ? lastDue : undefined
})

const { profile } = useSession()
const suspensionText = computed(() => {
  const { owner, suspension } = props.schedule
  if (!suspension) return undefined
  const isOwn = owner?.id === profile.value?.id
  const who = isOwn ? 'you were' : `${owner?.name ?? deletedUserName} was`
  if (suspension.code === 'OWNER_WITHOUT_ACCESS')
    return `The Project became private, and ${who} not a member.`
  if (suspension.code !== 'OWNER_REMOVED') return suspension.message
  return isOwn ? 'You were removed from the Project.' : `${who} removed from the Project.`
})
const suspensionAdvice = mayTakeOver
  ? 'Switch it on to let it use your permission from then on. Its next Test Runs are yours.'
  : 'It stays off until somebody who may launch Test Runs switches it on.'

const actions = computed(() => {
  const { schedule } = props
  const items: DropdownMenuItem[] = [
    {
      label: 'Show its Test Runs',
      icon: 'i-lucide-history',
      to: testRunsLink(schedule.projectId, { scheduledRunId: schedule.id }),
    },
  ]
  if (mayTakeOver) {
    items.push({ label: 'Edit', icon: 'i-lucide-pencil', onSelect: () => emit('edit') })
  }
  if (mayUpdate) {
    items.push({
      label: schedule.hasWebhook ? 'Replace failure webhook' : 'Add failure webhook',
      icon: 'i-lucide-webhook',
      onSelect: () => emit('replace-webhook'),
    })
  }
  if (mayUpdate && schedule.hasWebhook) {
    items.push({
      label: 'Remove failure webhook',
      icon: 'i-lucide-bell-off',
      onSelect: () => emit('remove-webhook'),
    })
  }
  if (can('scheduled_runs:delete')) {
    items.push({
      label: 'Delete',
      icon: 'i-lucide-trash-2',
      color: 'error',
      onSelect: () => emit('delete'),
    })
  }
  return items
})
</script>

<template>
  <li :aria-labelledby="headingId" class="space-y-3 p-4 text-sm">
    <div class="flex items-start justify-between gap-4">
      <div class="min-w-0">
        <h2 :id="headingId" class="text-base font-medium wrap-anywhere text-highlighted">
          {{ schedule.name }}
        </h2>
        <p class="wrap-anywhere text-muted">
          <template v-if="words">{{ words }}</template>
          <code v-else>{{ schedule.cron }}</code>
          in {{ schedule.timeZone }} · launches
          <ULink
            :to="runPresetsLink(schedule.projectId)"
            class="text-highlighted underline hover:no-underline"
            >{{ schedule.runPresetName }}</ULink
          >
        </p>
      </div>
      <div class="flex shrink-0 items-center gap-2">
        <USwitch
          :model-value="schedule.enabled"
          :disabled="!mayToggle"
          :loading="toggling"
          :aria-label="`Run ${schedule.name} on schedule`"
          @update:model-value="emit('toggle')"
        />
        <UDropdownMenu :items="actions" :content="{ align: 'end' }">
          <UButton
            icon="i-lucide-ellipsis"
            color="neutral"
            variant="ghost"
            :aria-label="`Actions for ${schedule.name}`"
          />
        </UDropdownMenu>
      </div>
    </div>

    <dl class="grid gap-x-6 gap-y-3 sm:grid-cols-2 xl:grid-cols-[1fr_1fr_1fr_1.75fr]">
      <div>
        <dt class="text-xs text-muted">Next run</dt>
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
        <dt class="text-xs text-muted">Last run</dt>
        <dd v-if="schedule.lastRun" class="flex flex-wrap items-center gap-x-2 gap-y-1">
          <TestRunStatusBadge :run="schedule.lastRun" />
          <ULink
            :to="testRunLink(schedule.projectId, schedule.lastRun.id)"
            :aria-label="`Last Test Run of ${schedule.name}`"
            class="text-highlighted underline hover:no-underline"
          >
            <NuxtTime :datetime="schedule.lastRun.createdAt" relative numeric="auto" title />
          </ULink>
        </dd>
        <dd v-else>None yet</dd>
      </div>
      <div>
        <dt class="text-xs text-muted">Uses the permission of</dt>
        <dd class="wrap-anywhere">{{ schedule.owner?.name ?? deletedUserName }}</dd>
      </div>
      <div>
        <dt class="text-xs text-muted">Failure webhook</dt>
        <dd><ScheduledRunWebhook :schedule="schedule" /></dd>
      </div>
    </dl>

    <UAlert
      v-if="suspensionText"
      color="warning"
      variant="subtle"
      icon="i-lucide-calendar-off"
      :title="`Suspended: ${suspensionText}`"
      :description="suspensionAdvice"
      :ui="{ title: 'text-highlighted', description: 'text-default' }"
    />

    <p v-if="missedTime" class="flex items-start gap-1.5">
      <UIcon
        :name="missedTime.outcome === 'skipped' ? 'i-lucide-info' : 'i-lucide-triangle-alert'"
        class="mt-0.5 shrink-0"
        :class="missedTime.outcome === 'skipped' ? 'text-muted' : 'text-warning'"
      />
      <span>
        No Test Run at
        <NuxtTime
          :datetime="missedTime.dueAt"
          day="numeric"
          month="short"
          hour="2-digit"
          minute="2-digit"
          hour-cycle="h23"
          :time-zone="schedule.timeZone"
        />. {{ missedTime.message }}
      </span>
    </p>
  </li>
</template>
