<script setup lang="ts">
import { useTimeoutPoll } from '@vueuse/core'
import { describeError } from '~/api/api-error'

/** The Report Schedules of a Project. They are apart from Scheduled Runs. */
definePageMeta({ permission: 'user_acceptance:read' })

/** The server looks for due schedules as often. */
const pollIntervalMilliseconds = 10_000

const toast = useToast()
const { can } = useProjectPermissions()
const { deleteSchedule, listSchedules, projectId, updateSchedule } = useReportSchedules()

const listLatest = keepLastAnswer(listSchedules)
const {
  data: schedules,
  error,
  refresh,
} = useAsyncData(`report-schedules-${projectId}`, () => listLatest(undefined))
useTimeoutPoll(refresh, pollIntervalMilliseconds)

const mayCreate = can('user_acceptance:create')

const openedDialog = ref<'form' | 'deletion'>()
/** The one that the dialog is about. It stays while the dialog closes. */
const chosenSchedule = ref<ReportSchedule>()

function openDialog(dialog: 'form' | 'deletion', schedule?: ReportSchedule) {
  chosenSchedule.value = schedule
  openedDialog.value = dialog
}

function closeDialog() {
  openedDialog.value = undefined
}

const togglingId = ref<string>()

async function handleToggle({ id, enabled }: ReportSchedule) {
  togglingId.value = id
  try {
    await updateSchedule(id, { enabled: !enabled })
    await refresh()
    if (!enabled) {
      toast.add({
        title: 'The schedule is switched on',
        description: 'Its next drafts are prepared with your permission.',
        color: 'success',
      })
    }
  } catch (failure) {
    toast.add({
      title: enabled ? 'The schedule is still on' : 'The schedule is still off',
      description: describeError(failure, reportScheduleErrors),
      color: 'error',
    })
  } finally {
    togglingId.value = undefined
  }
}

async function deleteChosenSchedule() {
  if (!chosenSchedule.value) return
  await deleteSchedule(chosenSchedule.value.id)
  await refresh()
  toast.add({ title: 'Deleted the schedule', color: 'success' })
}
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
    <div class="flex items-end justify-between gap-4 max-sm:flex-col max-sm:items-start">
      <p class="max-w-prose text-sm text-muted">
        They prepare private Progress Report drafts at fixed times. Nothing is published or shared,
        and one draft makes up for the times that the platform missed.
      </p>
      <UButton
        v-if="mayCreate"
        class="shrink-0"
        label="New Report Schedule"
        icon="i-lucide-plus"
        @click="openDialog('form')"
      />
    </div>

    <RequestError
      v-if="error"
      title="The Report Schedules could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!schedules" role="status" aria-label="Loading the Report Schedules">
      <USkeleton class="h-40 w-full" />
    </div>
    <UEmpty
      v-else-if="schedules.length === 0"
      variant="outline"
      icon="i-lucide-calendar-clock"
      title="No report schedules yet"
      description="Let a draft of a confirmed review be prepared every week or every month."
    />
    <ul
      v-else
      role="list"
      aria-label="Report schedules"
      class="divide-y divide-default rounded-md border border-default"
    >
      <ReportScheduleItem
        v-for="schedule in schedules"
        :key="schedule.id"
        :schedule="schedule"
        :toggling="togglingId === schedule.id"
        @toggle="handleToggle(schedule)"
        @edit="openDialog('form', schedule)"
        @delete="openDialog('deletion', schedule)"
      />
    </ul>

    <ReportScheduleForm
      :open="openedDialog === 'form'"
      :schedule="chosenSchedule"
      @update:open="closeDialog"
      @saved="refresh()"
    />
    <ConfirmModal
      :open="openedDialog === 'deletion'"
      title="Delete this schedule?"
      description="Its drafts stay. Switch it off instead to keep the schedule."
      confirm-label="Delete"
      :action="deleteChosenSchedule"
      @update:open="closeDialog"
    />
  </div>
</template>
