<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { describeError, formErrors } from '~/api/api-error'

/** Chooses what to run and where, and launches it. `draft` says what to start with. */
const props = defineProps<{ environments: TargetEnvironment[]; draft: TestRunDraft }>()
const emit = defineEmits<{ launched: [run: TestRun] }>()

const { can } = usePermissions()
const { launchRun } = useTestRuns()

const schema = v.object({
  environmentId: v.pipe(v.string(), v.nonEmpty('Choose a Target Environment')),
  mode: v.picklist(['ui_headless', 'ui_live', 'api_only']),
  isSlowMotion: v.boolean(),
  files: v.pipe(
    v.array(v.string()),
    v.maxLength(maxTestRunFiles, `Choose at most ${maxTestRunFiles} Test Specs`),
  ),
  tags: v.pipe(
    v.array(testTagSchema),
    v.maxLength(maxTestRunTags, `Use at most ${maxTestRunTags} tags`),
  ),
  retries: v.pipe(v.number(), v.integer(), v.minValue(0), v.maxValue(maxTestRunRetries)),
})
type TestRunInput = v.InferOutput<typeof schema>

const suggestedEnvironment =
  props.environments.find(({ id }) => id === props.draft.environmentId) ??
  props.environments.find(({ isDefault }) => isDefault) ??
  props.environments[0]

const input = reactive<TestRunInput>({
  environmentId: suggestedEnvironment?.id ?? '',
  mode: props.draft.mode ?? 'ui_headless',
  isSlowMotion: props.draft.isSlowMotion ?? false,
  files: props.draft.files ?? [],
  tags: props.draft.tags ?? [],
  retries: Math.min(props.draft.retries ?? 0, maxTestRunRetries),
})
/** Refs by the ID of their Tracked Repository. They belong to one Target Environment. */
const refOverrides = ref<Record<string, string>>({})
watch(
  () => input.environmentId,
  () => (refOverrides.value = {}),
)

const environmentItems = computed(() =>
  props.environments.map(({ id, name }) => ({ value: id, label: name })),
)
const environment = computed(() => props.environments.find(({ id }) => id === input.environmentId))
const baseUrl = computed(() =>
  input.mode === 'api_only' ? environment.value?.apiBaseUrl : environment.value?.webBaseUrl,
)

const modeItems = Object.entries(launchModes).map(([value, { label, description }]) => ({
  value,
  label,
  description,
}))

/** Chosen Test Specs that the mode does not run. */
const leftOutFiles = computed(() =>
  input.mode === 'api_only' ? input.files.filter((path) => !isApiTestSpec(path)) : [],
)
const filesHelp = computed(() => {
  if (input.files.length > 0) return undefined
  return input.mode === 'api_only'
    ? `Without a choice, all Test Specs in ${apiFolder} run.`
    : 'Without a choice, all Test Specs run.'
})

const launching = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

function handleTagsChange(tags: string[]) {
  input.tags = [...new Set(tags.map(withAtSign))]
}

async function handleSubmit({ data: { isSlowMotion, ...data } }: FormSubmitEvent<TestRunInput>) {
  failure.value = undefined
  launching.value = true
  try {
    const run = await launchRun({
      ...data,
      // Only this mode has a browser that people can watch.
      ...(isSlowMotion && data.mode === 'ui_live' && { slowMotionMs: slowMotionMilliseconds }),
      refOverrides: Object.entries(refOverrides.value).map(([repositoryId, name]) => ({
        repositoryId,
        ref: name,
      })),
    })
    emit('launched', run)
  } catch (error) {
    // The API names the items of a list, such as `files.0`.
    form.value?.setErrors(
      formErrors(error).map(({ name, message }) => ({ name: name.split('.', 1)[0], message })),
    )
    failure.value = describeError(error, {
      NOT_FOUND: 'The Target Environment or a Tracked Repository no longer exists.',
    })
  } finally {
    launching.value = false
  }
}
</script>

<template>
  <UForm ref="form" :schema="schema" :state="input" class="space-y-6" @submit="handleSubmit">
    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />

    <UFormField label="Target Environment" name="environmentId">
      <USelect
        v-model="input.environmentId"
        :items="environmentItems"
        icon="i-lucide-server"
        class="w-full sm:w-72"
      />
      <template #help>
        <span v-if="baseUrl" class="break-all">Tests run against {{ baseUrl }}</span>
      </template>
    </UFormField>

    <UFormField name="mode">
      <URadioGroup v-model="input.mode" legend="Mode" :items="modeItems" variant="table" />
      <UCheckbox
        v-if="input.mode === 'ui_live'"
        v-model="input.isSlowMotion"
        label="Slow motion"
        description="The browser waits half a second before each action, so that you can follow it."
        class="mt-3"
      />
    </UFormField>

    <UFormField v-if="can('qa_assets:read')" label="Test Specs" name="files" :help="filesHelp">
      <TestSpecPicker v-model="input.files" :folder="folderOfMode(input.mode)" />
      <UAlert
        v-if="leftOutFiles.length > 0"
        role="status"
        color="warning"
        variant="subtle"
        class="mt-2"
        :ui="{ title: 'text-highlighted', description: 'text-default' }"
        title="API only does not run every chosen Test Spec"
        :description="`Not in ${apiFolder}: ${leftOutFiles.join(', ')}`"
      />
    </UFormField>

    <UFormField
      label="Tags"
      name="tags"
      help="Runs only tests with at least one of these tags, such as @smoke. Press Enter after each."
    >
      <UInputTags
        :model-value="input.tags"
        :placeholder="input.tags.length === 0 ? '@smoke' : undefined"
        add-on-blur
        class="w-full"
        @update:model-value="handleTagsChange"
      />
    </UFormField>

    <UFormField
      label="Retries"
      name="retries"
      help="How often a failed test is tried again. One that passes then counts as flaky."
    >
      <UInputNumber v-model="input.retries" :min="0" :max="maxTestRunRetries" class="w-28" />
    </UFormField>

    <TestRunRefOverrides
      v-if="input.environmentId"
      :key="input.environmentId"
      v-model="refOverrides"
      :environment-id="input.environmentId"
    />

    <UButton type="submit" label="Start Test Run" icon="i-lucide-play" :loading="launching" />
  </UForm>
</template>
