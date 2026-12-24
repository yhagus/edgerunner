<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { describeError } from '~/api/api-error'

/** Creates a Run Preset that starts with `draft`, or edits `preset` when there is one. */
const props = defineProps<{
  environments: TargetEnvironment[]
  draft?: TestRunDraft
  preset?: RunPreset
}>()
const emit = defineEmits<{ saved: [preset: RunPreset] }>()

const captureSchema = v.picklist(captureChoices)
const schema = v.object({
  ...testRunSettingsSchema.entries,
  name: nameSchema,
  description: v.pipe(
    v.string(),
    v.trim(),
    v.maxLength(maxPresetDescriptionLength, `Use at most ${maxPresetDescriptionLength} characters`),
  ),
  capture: v.object({ trace: captureSchema, video: captureSchema, screenshots: captureSchema }),
})
type PresetInput = v.InferOutput<typeof schema>

const { createPreset, projectId, updatePreset } = useRunPresets()

const input = ref(props.preset ? inputOf(props.preset) : newInput())

function newInput(): PresetInput {
  return {
    ...testRunSettingsOf(props.draft ?? {}, props.environments),
    name: '',
    description: '',
    capture: {
      trace: 'project_default',
      video: 'project_default',
      screenshots: 'project_default',
    },
  }
}

function inputOf(preset: RunPreset): PresetInput {
  const { name, description, environmentId, authState, files, tags, retries, capture } = preset
  return {
    name,
    description,
    // Stays empty after the Target Environment was deleted, so that the user chooses the next one.
    environmentId,
    authState,
    mode: isLaunchMode(preset.mode) ? preset.mode : 'ui_headless',
    isSlowMotion: preset.slowMotionMs > 0,
    files: [...files],
    tags: [...tags],
    retries,
    capture: {
      trace: captureChoiceOf(capture.trace),
      video: captureChoiceOf(capture.video),
      screenshots: captureChoiceOf(capture.screenshots),
    },
  }
}

const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

async function handleSubmit({ data }: FormSubmitEvent<PresetInput>) {
  failure.value = undefined
  saving.value = true
  try {
    emit('saved', await save(data))
  } catch (error) {
    form.value?.setErrors(testRunSettingsErrors(error))
    failure.value = describeError(error, {
      ...runPresetErrors,
      NOT_FOUND:
        'The Run Preset, its Target Environment or its Browser Auth State no longer exists.',
    })
  } finally {
    saving.value = false
  }
}

function save({ isSlowMotion, authState, ...data }: PresetInput) {
  // Keeps a pause that somebody set to another length through the API.
  const pause = props.preset?.slowMotionMs || slowMotionMilliseconds
  const authStateId = authState?.id ?? ''
  const body = { ...data, authStateId, slowMotionMs: isSlowMotion ? pause : 0 }
  return props.preset ? updatePreset(props.preset.id, body) : createPreset(body)
}
</script>

<template>
  <UForm ref="form" :schema="schema" :state="input" class="space-y-6" @submit="handleSubmit">
    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />

    <UFormField label="Name" name="name">
      <UInput
        v-model="input.name"
        autocomplete="off"
        placeholder="Smoke tests on stg"
        class="w-full"
      />
    </UFormField>
    <UFormField label="Description" name="description" hint="Optional">
      <UTextarea v-model="input.description" :rows="2" autoresize class="w-full" />
    </UFormField>

    <TestRunSettingsFields v-model="input" :environments="environments" is-preset />
    <RunPresetCapture v-model="input.capture" />

    <div class="flex flex-wrap gap-2">
      <UButton type="submit" :label="preset ? 'Save' : 'Create Run Preset'" :loading="saving" />
      <UButton label="Cancel" color="neutral" variant="outline" :to="runPresetsLink(projectId)" />
    </div>
  </UForm>
</template>
