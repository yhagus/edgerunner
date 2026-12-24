<script setup lang="ts">
/** The form of a new Run Preset. `newRunPresetLink` fills it in. */
definePageMeta({ permission: 'run_presets:create' })

const toast = useToast()
const { projectId } = useRunPresets()

const draft = testRunDraftOf(useRoute().query)

async function handleSaved({ name }: RunPreset) {
  toast.add({ title: `Created ${name}`, color: 'success' })
  await navigateTo(runPresetsLink(projectId))
}
</script>

<template>
  <div class="max-w-2xl space-y-4">
    <RunPresetHeading title="New Run Preset" />
    <TargetEnvironmentChoices v-slot="{ environments }">
      <RunPresetForm :environments="environments" :draft="draft" @saved="handleSaved" />
    </TargetEnvironmentChoices>
  </div>
</template>
