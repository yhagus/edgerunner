<script setup lang="ts">
import { useTimeoutPoll } from '@vueuse/core'
import { describeError } from '~/api/api-error'

/** The Scheduled Runs of a Project, with what came of them. */
definePageMeta({ permission: 'scheduled_runs:read' })

/** The server looks for due schedules as often. */
const pollIntervalMilliseconds = 10_000

const toast = useToast()
const { can } = useProjectPermissions()
const { listPresets } = useRunPresets()
const { deleteSchedule, listSchedules, projectId, removeWebhook, updateSchedule } =
  useScheduledRuns()

const listLatest = keepLastAnswer(listSchedules)
const {
  data: schedules,
  error,
  refresh,
} = useAsyncData(`scheduled-runs-${projectId}`, () => listLatest(undefined))
useTimeoutPoll(refresh, pollIntervalMilliseconds)

const { data: presets } = useAsyncData(`schedule-presets-${projectId}`, async () =>
  can('run_presets:read') ? listPresets() : [],
)

const mayCreate = can('scheduled_runs:create') && can('test_runs:create')

type Dialog = 'form' | 'webhook-form' | 'webhook-removal' | 'deletion'

const openedDialog = ref<Dialog>()
/** The one that the dialog is about. It stays while the dialog closes. */
const chosenSchedule = ref<ScheduledRun>()

function openDialog(dialog: Dialog, schedule?: ScheduledRun) {
  chosenSchedule.value = schedule
  openedDialog.value = dialog
}

function closeDialog() {
  openedDialog.value = undefined
}

const togglingId = ref<string>()

async function handleToggle({ id, name, enabled }: ScheduledRun) {
  togglingId.value = id
  try {
    await updateSchedule(id, { enabled: !enabled })
    await refresh()
    if (!enabled) {
      toast.add({
        title: `${name} is switched on`,
        description:
          'Its next Test Runs are yours: they use your permission, and only you can control them.',
        color: 'success',
      })
    }
  } catch (failure) {
    toast.add({
      title: enabled ? `${name} is still on` : `${name} is still off`,
      description: describeError(failure, scheduledRunErrors),
      color: 'error',
    })
  } finally {
    togglingId.value = undefined
  }
}

async function removeChosenWebhook() {
  if (!chosenSchedule.value) return
  const { id, name } = chosenSchedule.value
  await removeWebhook(id)
  await refresh()
  toast.add({ title: `Removed the webhook of ${name}`, color: 'success' })
}

async function deleteChosenSchedule() {
  if (!chosenSchedule.value) return
  const { id, name } = chosenSchedule.value
  await deleteSchedule(id)
  await refresh()
  toast.add({ title: `Deleted ${name}`, color: 'success' })
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex items-end justify-between gap-4 max-sm:flex-col max-sm:items-start">
      <p class="max-w-prose text-sm text-muted">
        They launch a Run Preset at fixed times. A time is skipped while the previous Test Run is
        still going on, and one Test Run makes up for the times that the platform missed.
      </p>
      <UButton
        v-if="mayCreate && presets && presets.length > 0"
        class="shrink-0"
        label="New Scheduled Run"
        icon="i-lucide-plus"
        @click="openDialog('form')"
      />
    </div>

    <RequestError
      v-if="error"
      title="The Scheduled Runs could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!schedules" role="status" aria-label="Loading the Scheduled Runs">
      <USkeleton class="h-40 w-full" />
    </div>
    <UEmpty
      v-else-if="schedules.length === 0"
      variant="outline"
      icon="i-lucide-calendar-clock"
      title="No Scheduled Runs yet"
      :description="
        presets?.length === 0
          ? 'A Scheduled Run launches a Run Preset, and this Project has none yet.'
          : 'Let a Run Preset run every night or every Monday, and get a message when it fails.'
      "
      :actions="
        presets?.length === 0 && can('run_presets:create')
          ? [{ label: 'New Run Preset', icon: 'i-lucide-plus', to: newRunPresetLink(projectId) }]
          : []
      "
    />
    <ul
      v-else
      role="list"
      aria-label="Scheduled Runs"
      class="divide-y divide-default rounded-md border border-default"
    >
      <ScheduledRunItem
        v-for="schedule in schedules"
        :key="schedule.id"
        :schedule="schedule"
        :toggling="togglingId === schedule.id"
        @toggle="handleToggle(schedule)"
        @edit="openDialog('form', schedule)"
        @replace-webhook="openDialog('webhook-form', schedule)"
        @remove-webhook="openDialog('webhook-removal', schedule)"
        @delete="openDialog('deletion', schedule)"
      />
    </ul>

    <ScheduledRunForm
      :open="openedDialog === 'form'"
      :presets="presets ?? []"
      :schedule="chosenSchedule"
      @update:open="closeDialog"
      @saved="refresh()"
    />
    <ScheduledRunWebhookForm
      :open="openedDialog === 'webhook-form'"
      :schedule="chosenSchedule"
      @update:open="closeDialog"
      @saved="refresh()"
    />
    <ConfirmModal
      :open="openedDialog === 'webhook-removal'"
      :title="`Remove the webhook of ${chosenSchedule?.name}?`"
      description="Nobody is told about failures any more, and a report that waits for another attempt is dropped. Its URL and headers are saved nowhere else."
      confirm-label="Remove webhook"
      :action="removeChosenWebhook"
      @update:open="closeDialog"
    />
    <ConfirmModal
      :open="openedDialog === 'deletion'"
      :title="`Delete ${chosenSchedule?.name}?`"
      description="Its Test Runs stay in the history and keep its name. Its failure webhook is deleted with it. Switch it off instead to keep both."
      confirm-label="Delete"
      :action="deleteChosenSchedule"
      @update:open="closeDialog"
    />
  </div>
</template>
