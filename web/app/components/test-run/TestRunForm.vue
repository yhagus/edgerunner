<script setup lang="ts">
import type { FormSubmitEvent } from '@nuxt/ui'
import { describeError } from '~/api/api-error'

/** Chooses what to run and where, and launches it. `draft` says what to start with. */
const props = defineProps<{ environments: TargetEnvironment[]; draft: TestRunDraft }>()
const emit = defineEmits<{ launched: [run: TestRun] }>()

const { can } = usePermissions()
const { launchRun, projectId } = useTestRuns()

const input = ref(testRunSettingsOf(props.draft, props.environments))
/** They belong to one Target Environment. */
const refOverrides = ref<RefOverrides>(
  input.value.environmentId === props.draft.environmentId ? { ...props.draft.refOverrides } : {},
)
watch(
  () => input.value.environmentId,
  () => (refOverrides.value = {}),
)

const launching = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

async function handleSubmit({
  data: { isSlowMotion, authState, ...data },
}: FormSubmitEvent<TestRunSettings>) {
  failure.value = undefined
  launching.value = true
  try {
    const run = await launchRun({
      ...data,
      authStateId: authState?.id ?? '',
      // Only this mode has a browser that people can watch.
      ...(isSlowMotion && data.mode === 'ui_live' && { slowMotionMs: slowMotionMilliseconds }),
      refOverrides: Object.entries(refOverrides.value).map(([repositoryId, name]) => ({
        repositoryId,
        ref: name,
      })),
    })
    emit('launched', run)
  } catch (error) {
    form.value?.setErrors(testRunSettingsErrors(error))
    failure.value = describeError(error, {
      NOT_FOUND:
        'The Target Environment, its Browser Auth State or a Tracked Repository no longer exists.',
    })
  } finally {
    launching.value = false
  }
}
</script>

<template>
  <UForm
    ref="form"
    :schema="testRunSettingsSchema"
    :state="input"
    class="space-y-6"
    @submit="handleSubmit"
  >
    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />

    <TestRunSettingsFields v-model="input" :environments="environments" />

    <TestRunRefOverrides
      v-if="input.environmentId"
      :key="input.environmentId"
      v-model="refOverrides"
      :environment-id="input.environmentId"
    />

    <div class="flex flex-wrap gap-2">
      <UButton type="submit" label="Start Test Run" icon="i-lucide-play" :loading="launching" />
      <UButton
        v-if="can('run_presets:create')"
        label="Save as Run Preset"
        icon="i-lucide-bookmark-plus"
        color="neutral"
        variant="outline"
        :to="newRunPresetLink(projectId, input)"
      />
    </div>
  </UForm>
</template>
