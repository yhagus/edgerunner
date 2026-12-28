<script setup lang="ts">
/** Chooses what to run, where and how, in the form of a Test Run or a Run Preset. */
const props = defineProps<{
  environments: TargetEnvironment[]
  /** A saved mode is only the usual one: each launch can show the browser instead. */
  isPreset?: boolean
  /** The Target Environment that the user has to replace, because it was deleted. */
  deletedEnvironment?: string
}>()
const settings = defineModel<TestRunSettings>({ required: true })

const { can } = useProjectPermissions()

const environmentItems = computed(() =>
  props.environments.map(({ id, name }) => ({ value: id, label: name })),
)
const baseUrl = computed(() => {
  const environment = props.environments.find(({ id }) => id === settings.value.targetEnvironmentId)
  return settings.value.mode === 'api_only' ? environment?.apiBaseUrl : environment?.webBaseUrl
})
const modeItems = Object.entries(launchModes).map(([value, { label, description }]) => ({
  value,
  label,
  description,
}))

const hasSlowMotion = computed(
  () =>
    settings.value.mode === 'ui_live' || (props.isPreset && settings.value.mode === 'ui_headless'),
)

/** Keeps a pause of another length that somebody set through the API. */
const pauseMs = settings.value.slowMotionMs || slowMotionMilliseconds
const pauseText = pauseMs === slowMotionMilliseconds ? 'half a second' : `${pauseMs} ms`
const isSlowMotion = computed({
  get: () => settings.value.slowMotionMs > 0,
  set: (isSlow) => (settings.value.slowMotionMs = isSlow ? pauseMs : 0),
})

/** Chosen Test Specs that the mode does not run. */
const leftOutFiles = computed(() => {
  const { files, mode } = settings.value
  return mode === 'api_only' ? files.filter((path) => !isApiTestSpec(path)) : []
})
const filesHelp = computed(() => {
  if (settings.value.files.length > 0) return undefined
  return settings.value.mode === 'api_only'
    ? `Without a choice, all Test Specs in ${apiFolder} run.`
    : 'Without a choice, all Test Specs run.'
})

const deletedEnvironmentName = ref(props.deletedEnvironment)
watch(
  () => props.environments,
  (environments, earlier) => {
    const isChosen = ({ id }: TargetEnvironment) => id === settings.value.targetEnvironmentId
    if (!settings.value.targetEnvironmentId || environments.some(isChosen)) return
    deletedEnvironmentName.value = earlier.find(isChosen)?.name
    settings.value.targetEnvironmentId = ''
  },
)

// A Browser Auth State belongs to one Target Environment.
watch(
  () => settings.value.targetEnvironmentId,
  () => (settings.value.authState = null),
)
</script>

<template>
  <UFormField label="Target Environment" name="targetEnvironmentId">
    <UAlert
      v-if="deletedEnvironmentName && !settings.targetEnvironmentId"
      role="status"
      color="warning"
      variant="subtle"
      class="mb-2"
      :title="`The Target Environment ${deletedEnvironmentName} was deleted`"
      description="Choose another one. Its Browser Auth States and chosen refs are gone too."
      :ui="{ title: 'text-highlighted', description: 'text-default' }"
    />
    <USelect
      v-model="settings.targetEnvironmentId"
      :items="environmentItems"
      icon="i-lucide-server"
      placeholder="Choose one"
      class="w-full sm:w-72"
    />
    <template #help>
      <span v-if="baseUrl" class="break-all">Tests run against {{ baseUrl }}</span>
    </template>
  </UFormField>

  <BrowserAuthStateSelect
    v-if="settings.targetEnvironmentId"
    :key="settings.targetEnvironmentId"
    v-model="settings.authState"
    :environment-id="settings.targetEnvironmentId"
  />

  <UFormField name="mode">
    <URadioGroup v-model="settings.mode" legend="Mode" :items="modeItems" variant="table" />
    <UCheckbox
      v-if="hasSlowMotion"
      v-model="isSlowMotion"
      :label="settings.mode === 'ui_live' ? 'Slow motion' : 'Slow motion when watched live'"
      :description="`The browser waits ${pauseText} before each action, so that you can follow it.`"
      class="mt-3"
    />
  </UFormField>

  <UFormField v-if="can('qa_assets:read')" label="Test Specs" name="files" :help="filesHelp">
    <TestSpecPicker v-model="settings.files" :folder="folderOfMode(settings.mode)" />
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
    <TestTagInput v-model="settings.tags" />
  </UFormField>

  <UFormField
    label="Retries"
    name="retries"
    help="How often a failed test is tried again. One that passes then counts as flaky."
  >
    <UInputNumber v-model="settings.retries" :min="0" :max="maxTestRunRetries" class="w-28" />
  </UFormField>

  <TestRunCapture v-model="settings.capture" />
</template>
