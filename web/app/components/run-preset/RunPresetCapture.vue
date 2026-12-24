<script setup lang="ts">
/** Chooses what the Test Runs of a Run Preset record. */
const capture = defineModel<Record<keyof CaptureSettings, CaptureChoice>>({ required: true })
</script>

<template>
  <fieldset class="space-y-3">
    <legend class="text-sm font-medium text-default">Recordings</legend>
    <p class="text-sm text-muted">
      They take the place of the Playwright configuration in the QA Assets. A Test Spec that sets
      its own with <code>test.use</code> keeps it.
    </p>
    <div class="grid gap-3 sm:grid-cols-3">
      <UFormField label="Traces" name="capture.trace">
        <USelect v-model="capture.trace" :items="captureItems" class="w-full" />
      </UFormField>
      <UFormField label="Videos" name="capture.video">
        <USelect v-model="capture.video" :items="captureItems" class="w-full" />
      </UFormField>
      <UFormField label="Screenshots" name="capture.screenshots">
        <USelect v-model="capture.screenshots" :items="captureItems" class="w-full" />
      </UFormField>
    </div>
  </fieldset>
</template>
