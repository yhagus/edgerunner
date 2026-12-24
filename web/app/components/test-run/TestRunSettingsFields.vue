<script setup lang="ts">
/** Chooses what to run, where and how, in the form of a Test Run or a Run Preset. */
const props = defineProps<{
  environments: TargetEnvironment[]
  /** A saved mode is only the usual one: each launch can show the browser instead. */
  isPreset?: boolean
}>()
const settings = defineModel<TestRunSettings>({ required: true })

const { can } = usePermissions()

const environmentItems = computed(() =>
  props.environments.map(({ id, name }) => ({ value: id, label: name })),
)
const baseUrl = computed(() => {
  const environment = props.environments.find(({ id }) => id === settings.value.environmentId)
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

// A Browser Auth State belongs to one Target Environment.
watch(
  () => settings.value.environmentId,
  () => (settings.value.authState = null),
)

function handleTagsChange(tags: string[]) {
  settings.value.tags = [...new Set(tags.map(withAtSign))]
}
</script>

<template>
  <UFormField label="Target Environment" name="environmentId">
    <USelect
      v-model="settings.environmentId"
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
    v-if="settings.environmentId"
    :key="settings.environmentId"
    v-model="settings.authState"
    :environment-id="settings.environmentId"
  />

  <UFormField name="mode">
    <URadioGroup v-model="settings.mode" legend="Mode" :items="modeItems" variant="table" />
    <UCheckbox
      v-if="hasSlowMotion"
      v-model="settings.isSlowMotion"
      :label="settings.mode === 'ui_live' ? 'Slow motion' : 'Slow motion when watched live'"
      description="The browser waits half a second before each action, so that you can follow it."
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
    <UInputTags
      :model-value="settings.tags"
      :placeholder="settings.tags.length === 0 ? '@smoke' : undefined"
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
    <UInputNumber v-model="settings.retries" :min="0" :max="maxTestRunRetries" class="w-28" />
  </UFormField>
</template>
