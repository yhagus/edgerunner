<script setup lang="ts">
/** The Run Presets of a Project, each launched with one click. */
definePageMeta({ permission: 'run_presets:read' })

const toast = useToast()
const { can } = useProjectPermissions()
const { deletePreset, listPresets, projectId } = useRunPresets()
const { listSchedules } = useScheduledRuns()

const {
  data: presets,
  error,
  refresh,
} = useAsyncData(`run-presets-${projectId}`, () => listPresets())
const { data: schedules } = useAsyncData(`preset-schedules-${projectId}`, async () =>
  can('scheduled_runs:read') ? listSchedules() : [],
)

function schedulesOf(preset: RunPreset): ScheduledRun[] {
  return (schedules.value ?? []).filter(({ runPresetId }) => runPresetId === preset.id)
}

const deletionOpen = ref(false)
const deletedPreset = ref<RunPreset>()

function handleDelete(preset: RunPreset) {
  deletedPreset.value = preset
  deletionOpen.value = true
}

async function deleteChosenPreset() {
  if (!deletedPreset.value) return
  const { id, name } = deletedPreset.value
  await deletePreset(id)
  await refresh()
  toast.add({ title: `Deleted ${name}`, color: 'success' })
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex items-end justify-between gap-4 max-sm:flex-col max-sm:items-start">
      <p class="max-w-prose text-sm text-muted">
        Saved settings for Test Runs that you launch again and again, such as a regression suite.
      </p>
      <UButton
        v-if="can('run_presets:create')"
        class="shrink-0"
        label="New Run Preset"
        icon="i-lucide-plus"
        :to="newRunPresetLink(projectId)"
      />
    </div>

    <RequestError
      v-if="error"
      title="The Run Presets could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!presets" role="status" aria-label="Loading the Run Presets">
      <USkeleton class="h-40 w-full" />
    </div>
    <UEmpty
      v-else-if="presets.length === 0"
      variant="outline"
      icon="i-lucide-bookmark"
      title="No Run Presets yet"
      description="A Run Preset remembers the Target Environment, the Test Specs or tags, the mode and what is recorded, so that everybody launches the same."
    />
    <ul
      v-else
      role="list"
      aria-label="Run Presets"
      class="grid gap-4 md:grid-cols-2 2xl:grid-cols-3"
    >
      <RunPresetCard
        v-for="preset in presets"
        :key="preset.id"
        :preset="preset"
        :schedules="schedulesOf(preset)"
        @delete="handleDelete(preset)"
      />
    </ul>

    <ConfirmModal
      v-model:open="deletionOpen"
      :title="`Delete ${deletedPreset?.name}?`"
      description="Its Test Runs stay in the history and keep its name. A Run Preset that a Scheduled Run launches cannot be deleted."
      confirm-label="Delete"
      :error-messages="runPresetErrors"
      :action="deleteChosenPreset"
    >
      <template #failure-details>
        <UButton
          v-if="can('scheduled_runs:read')"
          label="Open the Scheduled Runs"
          color="neutral"
          variant="outline"
          class="mt-3"
          :to="scheduledRunsLink(projectId)"
        />
      </template>
    </ConfirmModal>
  </div>
</template>
