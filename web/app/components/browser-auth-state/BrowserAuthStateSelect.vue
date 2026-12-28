<script setup lang="ts">
/** Chooses the Browser Auth State that Test Runs on a Target Environment start with. */
const props = defineProps<{ environmentId: string }>()
/** Null for none. The ID is empty when the chosen one was deleted. */
const chosen = defineModel<ChosenAuthState | null>({ required: true })

const { can } = useProjectPermissions()
const { listAuthStates } = useBrowserAuthStates()

const { data: states, error } = useAsyncData(
  `browser-auth-state-choices-${props.environmentId}`,
  async () => (can('browser_auth_states:read') ? listAuthStates(props.environmentId) : undefined),
)
watch(
  states,
  (known) => {
    if (!known || !chosen.value || known.some(({ id }) => id === chosen.value?.id)) return
    chosen.value = { id: '', label: chosen.value.label }
  },
  { immediate: true },
)

/** A select cannot have an empty value. */
const none = 'none'
const items = computed(() => {
  // Until the others are there, at least the chosen one has its name.
  const choices: ChosenAuthState[] = states.value ?? (chosen.value?.id ? [chosen.value] : [])
  return [
    { value: none, label: 'None, start signed out' },
    ...choices.map(({ id, label }) => ({ value: id, label })),
  ]
})
const isDeleted = computed(() => chosen.value?.id === '')
const value = computed({
  // Shows the placeholder for a deleted one, because the user has to decide.
  get: () => (isDeleted.value ? undefined : (chosen.value?.id ?? none)),
  set(id) {
    const state = states.value?.find((choice) => choice.id === id)
    chosen.value = state ? { id: state.id, label: state.label } : null
  },
})

const help = computed(() => {
  if (error.value) return 'The Browser Auth States could not load. Reload the page to choose one.'
  if (states.value?.length === 0) {
    return 'None is saved for this Target Environment yet. Take control of a live browser, sign in there and choose Save Auth State.'
  }
  return 'Browsers and API requests of the tests start with its cookies and storage, so signed in.'
})
</script>

<template>
  <UFormField label="Browser Auth State" name="authState" :help="help">
    <UAlert
      v-if="isDeleted"
      role="status"
      color="warning"
      variant="subtle"
      class="mb-2"
      :title="`${chosen?.label} was deleted`"
      description="Choose another Browser Auth State, or none to test signed out."
      :ui="{ title: 'text-highlighted', description: 'text-default' }"
    />
    <USelect
      v-model="value"
      :items="items"
      icon="i-lucide-cookie"
      placeholder="Choose one, or none"
      class="w-full sm:w-72"
    />
  </UFormField>
</template>
