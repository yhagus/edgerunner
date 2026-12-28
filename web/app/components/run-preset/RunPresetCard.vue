<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'
import { describeError } from '~/api/api-error'

/** One Run Preset, to launch with one click. */
const props = defineProps<{
  preset: RunPreset
  /** The Scheduled Runs that launch it. */
  schedules: ScheduledRun[]
}>()
const emit = defineEmits<{ delete: [] }>()

const toast = useToast()
const { can } = useProjectPermissions()
const { launchPreset } = useRunPresets()
const headingId = useId()

const isEnvironmentMissing = computed(() => !props.preset.targetEnvironmentId)
const isAuthStateMissing = computed(() => props.preset.authState?.id === '')
/** Says what was deleted without which it cannot run. */
const obstacle = computed(() => {
  if (isEnvironmentMissing.value) return 'Its Target Environment was deleted, so it cannot run.'
  if (!isAuthStateMissing.value) return undefined
  return `Its Browser Auth State ${props.preset.authState?.label} was deleted, so it cannot run.`
})
/** A browser that is shown anyway, and API tests without one, need no second button. */
const canWatchInstead = computed(() => props.preset.mode === 'ui_headless')

const facts = computed(() => {
  const { authState, mode, retries, slowMotionMs, capture } = props.preset
  return [
    { term: 'Mode', text: testRunMode(mode).label },
    ...(authState?.id ? [{ term: 'Signed in with', text: authState.label }] : []),
    { term: 'Retries', text: String(retries) },
    ...(slowMotionMs > 0
      ? [{ term: 'Slow motion, when live', text: `${slowMotionMs} ms before each action` }]
      : []),
    { term: 'Recordings', text: captureText(capture) },
  ]
})

const actions = computed(() => {
  const { id, name, projectId } = props.preset
  const items: DropdownMenuItem[] = [
    {
      label: 'Show its Test Runs',
      icon: 'i-lucide-history',
      to: testRunsLink(projectId, { runPresetId: id }),
    },
  ]
  if (can('run_presets:update')) {
    items.push({ label: 'Edit', icon: 'i-lucide-pencil', to: runPresetLink(projectId, id) })
  }
  if (can('run_presets:delete')) {
    items.push({
      label: 'Delete',
      icon: 'i-lucide-trash-2',
      color: 'error',
      'aria-label': `Delete ${name}`,
      onSelect: () => emit('delete'),
    })
  }
  return items
})

/** Which button launches right now. */
const launching = ref<'as_saved' | 'live'>()

async function handleLaunch(way: 'as_saved' | 'live') {
  const { id, name, projectId } = props.preset
  launching.value = way
  try {
    const run = await launchPreset(id, way === 'live' ? 'ui_live' : undefined)
    await navigateTo(testRunLink(projectId, run.id))
  } catch (error) {
    toast.add({
      title: `${name} was not launched`,
      description: describeError(error, runPresetErrors),
      color: 'error',
    })
  } finally {
    launching.value = undefined
  }
}
</script>

<template>
  <li
    :aria-labelledby="headingId"
    class="flex flex-col gap-3 rounded-md border border-default p-4 text-sm"
  >
    <div class="flex items-start justify-between gap-2">
      <div class="min-w-0">
        <h2 :id="headingId" class="text-base font-medium wrap-anywhere text-highlighted">
          {{ preset.name }}
        </h2>
        <p v-if="preset.description" class="wrap-anywhere whitespace-pre-line text-muted">
          {{ preset.description }}
        </p>
      </div>
      <UDropdownMenu :items="actions" :content="{ align: 'end' }">
        <UButton
          icon="i-lucide-ellipsis"
          color="neutral"
          variant="ghost"
          :aria-label="`Actions for ${preset.name}`"
        />
      </UDropdownMenu>
    </div>

    <p class="wrap-anywhere">
      {{ testRunSelection(preset) }}
      <template v-if="!isEnvironmentMissing">on {{ preset.targetEnvironmentName }}</template>
    </p>
    <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1">
      <template v-for="{ term, text } in facts" :key="term">
        <dt class="text-muted">{{ term }}</dt>
        <dd class="wrap-anywhere">{{ text }}</dd>
      </template>
      <template v-if="schedules.length > 0">
        <dt class="text-muted">Scheduled Runs</dt>
        <dd class="wrap-anywhere">
          <ULink
            :to="scheduledRunsLink(preset.projectId)"
            class="text-highlighted underline hover:no-underline"
            >{{ schedules.map(({ name }) => name).join(', ') }}</ULink
          >
        </dd>
      </template>
    </dl>
    <p v-if="obstacle" class="flex items-start gap-1.5">
      <UIcon name="i-lucide-triangle-alert" class="mt-0.5 shrink-0 text-warning" />
      <span>
        {{ obstacle }}
        <ULink
          v-if="can('run_presets:update')"
          :to="runPresetLink(preset.projectId, preset.id)"
          class="text-highlighted underline hover:no-underline"
          >{{ isEnvironmentMissing ? 'Choose another one' : 'Choose another one, or none' }}</ULink
        >
      </span>
    </p>

    <div v-if="can('test_runs:create')" class="mt-auto flex flex-wrap gap-2 pt-1">
      <UButton
        :label="preset.mode === 'ui_live' ? 'Run & Watch Live' : 'Run'"
        :aria-label="preset.mode === 'ui_live' ? undefined : `Run ${preset.name}`"
        :icon="preset.mode === 'ui_live' ? 'i-lucide-monitor-play' : 'i-lucide-play'"
        :loading="launching === 'as_saved'"
        :disabled="obstacle !== undefined || launching !== undefined"
        @click="handleLaunch('as_saved')"
      />
      <UButton
        v-if="canWatchInstead"
        label="Run & Watch Live"
        icon="i-lucide-monitor-play"
        color="neutral"
        variant="outline"
        :loading="launching === 'live'"
        :disabled="obstacle !== undefined || launching !== undefined"
        @click="handleLaunch('live')"
      />
    </div>
  </li>
</template>
