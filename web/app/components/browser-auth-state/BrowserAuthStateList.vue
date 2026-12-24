<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'

/** The Browser Auth States of a Target Environment. What is in them stays hidden. */
const props = defineProps<{ environment: TargetEnvironment }>()

const toast = useToast()
const { can } = usePermissions()
const headingId = useId()
// Opening another Target Environment creates this component anew.
const environmentId = props.environment.id
const { deleteAuthState, listAuthStates } = useBrowserAuthStates()
const { listPresets } = useRunPresets()

const {
  data: states,
  error,
  refresh,
} = useAsyncData(`browser-auth-states-${environmentId}`, () => listAuthStates(environmentId))

const maySeePresets = can('run_presets:read')
const { data: presets } = useAsyncData(`browser-auth-state-presets-${environmentId}`, async () =>
  maySeePresets ? listPresets() : [],
)

function presetsWith({ id }: BrowserAuthState): RunPreset[] {
  return (presets.value ?? []).filter(({ authState }) => authState?.id === id)
}

/** On a phone, the label has this below it. */
const wideOnly = { class: { th: 'hidden md:table-cell', td: 'hidden md:table-cell' } }
const columns = computed((): TableColumn<BrowserAuthState>[] => [
  { accessorKey: 'label', header: 'Label', meta: { class: { td: 'w-full whitespace-normal' } } },
  ...(maySeePresets
    ? [
        {
          id: 'presets',
          header: 'Used by',
          meta: {
            class: { ...wideOnly.class, td: `${wideOnly.class.td} min-w-36 whitespace-normal` },
          },
        },
      ]
    : []),
  { accessorKey: 'capturedAt', header: 'Saved', meta: wideOnly },
  ...(can('browser_auth_states:delete')
    ? [{ id: 'actions', header: () => h('span', { class: 'sr-only' }, 'Actions') }]
    : []),
])

const deletionOpen = ref(false)
const deletedState = ref<BrowserAuthState>()
const deletionText = computed(() => {
  const names = deletedState.value ? presetsWith(deletedState.value).map(({ name }) => name) : []
  const consequence =
    names.length > 0
      ? `These Run Presets start signed in with it, and cannot run until they get another one or none: ${names.join(', ')}.`
      : 'No Run Preset uses it.'
  return `${consequence} Test Runs that are queued with it end without testing. To get such a login again, somebody has to sign in once more.`
})

function handleDelete(state: BrowserAuthState) {
  deletedState.value = state
  deletionOpen.value = true
}

async function deleteState() {
  if (!deletedState.value) return
  await deleteAuthState(deletedState.value)
  await refresh()
  toast.add({ title: `Deleted ${deletedState.value.label}`, color: 'success' })
}
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <div class="space-y-1">
      <h3 :id="headingId" class="font-semibold text-highlighted">Browser Auth States</h3>
      <p class="max-w-prose text-sm text-muted">
        Saved browser sessions, with which Test Runs start signed in. Nobody can see the cookies and
        tokens in them.
      </p>
    </div>

    <RequestError
      v-if="error"
      title="The Browser Auth States could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!states" role="status" aria-label="Loading Browser Auth States">
      <USkeleton class="h-24 w-full" />
    </div>
    <UTable
      v-else
      :data="states"
      :columns="columns"
      :get-row-id="(state) => state.id"
      caption="Browser Auth States"
      class="rounded-md border border-default"
    >
      <template #empty>
        <UEmpty
          variant="naked"
          icon="i-lucide-cookie"
          title="No Browser Auth States yet"
          description="Launch a Test Run with a visible browser, take control, sign in and choose Save Auth State. Test Runs can then skip SSO and one-time codes."
        />
      </template>
      <template #label-cell="{ row: { original: state } }">
        <p class="wrap-anywhere text-highlighted">{{ state.label }}</p>
        <p class="text-xs text-muted">{{ browserAuthStateContent(state) }}</p>
        <p class="text-xs text-muted md:hidden">
          Saved <NuxtTime :datetime="state.capturedAt" relative numeric="auto" title /> by
          {{ state.capturedBy?.name ?? 'a deleted account' }}
        </p>
        <div v-if="presetsWith(state).length > 0" class="mt-1 text-xs text-muted md:hidden">
          Used by
          <ULink
            v-for="preset in presetsWith(state)"
            :key="preset.id"
            :to="runPresetsLink(environment.projectId)"
            class="me-2 wrap-anywhere text-highlighted underline"
            >{{ preset.name }}</ULink
          >
        </div>
      </template>
      <template #presets-cell="{ row: { original: state } }">
        <ul v-if="presetsWith(state).length > 0" role="list">
          <li v-for="preset in presetsWith(state)" :key="preset.id" class="wrap-anywhere">
            <ULink
              :to="runPresetsLink(environment.projectId)"
              class="text-highlighted hover:underline"
              >{{ preset.name }}</ULink
            >
          </li>
        </ul>
        <span v-else class="text-muted">No Run Preset</span>
      </template>
      <template #capturedAt-cell="{ row: { original: state } }">
        <NuxtTime :datetime="state.capturedAt" relative numeric="auto" title />
        <p class="text-xs text-muted">by {{ state.capturedBy?.name ?? 'a deleted account' }}</p>
      </template>
      <template #actions-cell="{ row: { original: state } }">
        <div class="flex justify-end">
          <UButton
            icon="i-lucide-trash-2"
            color="neutral"
            variant="ghost"
            :aria-label="`Delete ${state.label}`"
            @click="handleDelete(state)"
          />
        </div>
      </template>
    </UTable>

    <ConfirmModal
      v-model:open="deletionOpen"
      :title="`Delete ${deletedState?.label}?`"
      :description="deletionText"
      confirm-label="Delete"
      :action="deleteState"
    />
  </section>
</template>
