<script setup lang="ts">
/** Edits a Run Preset. */
definePageMeta({ permission: 'run_presets:update' })

const toast = useToast()
const { projectId, readPreset } = useRunPresets()
// Another Run Preset renders this page anew, so its ID is fixed.
const presetId = String(useRoute().params.presetId)

const {
  data: preset,
  error,
  refresh,
} = useAsyncData(`run-preset-${presetId}`, () => readPreset(presetId))

async function handleSaved({ name }: RunPreset) {
  toast.add({ title: `Saved ${name}`, color: 'success' })
  await navigateTo(runPresetsLink(projectId))
}
</script>

<template>
  <div class="max-w-2xl space-y-4">
    <RunPresetHeading
      :title="preset ? `Edit ${preset.name}` : 'Edit Run Preset'"
      note="Its Scheduled Runs follow every change from their next time on. Test Runs that exist stay as they are."
    />
    <RequestError
      v-if="error"
      title="The Run Preset could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!preset" role="status" aria-label="Loading the Run Preset">
      <USkeleton class="h-64 w-full" />
    </div>
    <TargetEnvironmentChoices v-else v-slot="{ environments }">
      <RunPresetForm :environments="environments" :preset="preset" @saved="handleSaved" />
    </TargetEnvironmentChoices>
  </div>
</template>
