<script setup lang="ts">
import type { FormSubmitEvent } from '@nuxt/ui'
import { apiErrorOf } from '~/api/api-error'

/** Chooses what to run and where, and launches it. `draft` says what to start with. */
const props = defineProps<{ environments: TargetEnvironment[]; draft: TestRunDraft }>()
const emit = defineEmits<{ launched: [run: TestRun] }>()

const { can } = useProjectPermissions()
const { launchRun, projectId } = useTestRuns()

const deletedEnvironment = deletedEnvironmentName(props.draft, props.environments)
const input = ref(testRunSettingsOf(props.draft, props.environments))
/** They belong to one Target Environment. */
const branchOverrides = ref<BranchOverrides>(
  input.value.targetEnvironmentId === props.draft.targetEnvironmentId
    ? { ...props.draft.branchOverrides }
    : {},
)
watch(
  () => input.value.targetEnvironmentId,
  () => (branchOverrides.value = {}),
)

const {
  failure,
  saving: launching,
  submit,
} = useSaveForm({
  errorMessages: {
    NOT_FOUND:
      'The Target Environment, its Browser Auth State or a Tracked Repository no longer exists.',
    AUTH_FORBIDDEN: 'Your role does not allow this Test Run, or not with this Browser Auth State.',
  },
  fieldErrors: testRunSettingsErrors,
})

async function handleSubmit({
  data: { authState, slowMotionMs, ...data },
}: FormSubmitEvent<TestRunSettings>) {
  const body = {
    ...data,
    authStateId: authState?.id ?? '',
    // Only this mode has a browser that people can watch.
    ...(data.mode === 'ui_live' && { slowMotionMs }),
    branchOverrides: Object.entries(branchOverrides.value).map(([repositoryId, name]) => ({
      repositoryId,
      ref: name,
    })),
  }
  await submit(async () => {
    try {
      emit('launched', await launchRun(body))
    } catch (error) {
      void markWhatIsGone(error, data.targetEnvironmentId)
      throw error
    }
  })
}

/** Loads the choices again after a refusal, so that the form shows what was deleted meanwhile. */
async function markWhatIsGone(error: unknown, environmentId: string) {
  const code = apiErrorOf(error)?.code
  if (code !== 'NOT_FOUND' && code !== 'VALIDATION_FAILED') return
  await refreshNuxtData([
    `environment-choices-${projectId}`,
    `browser-auth-state-choices-${environmentId}`,
  ])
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

    <TestRunSettingsFields
      v-model="input"
      :environments="environments"
      :deleted-environment="deletedEnvironment"
    />

    <TestRunBranchOverrides
      v-if="input.targetEnvironmentId"
      :key="input.targetEnvironmentId"
      v-model="branchOverrides"
      :environment-id="input.targetEnvironmentId"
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
