<script setup lang="ts">
import type { FormSubmitEvent } from '@nuxt/ui'
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'

/** Shows the limits of the runners, and changes them for those who may. */
const props = defineProps<{ settings: RunnerSettings }>()
const emit = defineEmits<{ saved: [settings: RunnerSettings] }>()

const api = useApi()
const toast = useToast()
const { can } = usePermissions()
const mayUpdate = computed(() => can('runner_settings:update'))

const draft = reactive(runnerSettingsDraft(props.settings))
const hasChanges = computed(
  () => JSON.stringify(draft) !== JSON.stringify(runnerSettingsDraft(props.settings)),
)
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

const containerLimit = computed(() => {
  const { maxConcurrent } = props.settings
  return maxConcurrent === 1
    ? 'With a limit of 1, up to 2 containers can exist.'
    : `With a limit of ${maxConcurrent}, up to ${2 * maxConcurrent} containers can exist.`
})

function handleReset() {
  Object.assign(draft, runnerSettingsDraft(props.settings))
  form.value?.clear()
  failure.value = undefined
}

async function handleSubmit({ data }: FormSubmitEvent<RunnerSettingsInput>) {
  const changes = changedRunnerSettings(props.settings, data)
  // The same time in other words, such as 60 min for 1 h.
  if (Object.keys(changes).length === 0) return handleReset()
  failure.value = undefined
  saving.value = true
  try {
    const saved = await unwrap(api.PATCH('/api/v1/runner-settings', { body: changes }))
    toast.add({ title: 'Saved the runner limits', color: 'success' })
    emit('saved', saved)
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UForm
    ref="form"
    :schema="runnerSettingsSchema"
    :state="draft"
    :disabled="!mayUpdate"
    class="max-w-2xl space-y-8"
    @submit="handleSubmit"
  >
    <div class="space-y-2 text-sm text-muted">
      <p>
        Limits for all Projects. A change applies to every turn and Test Run that starts after it.
        Those that run already go on as they started.
      </p>
      <p v-if="settings.updatedAt">
        Last changed <NuxtTime :datetime="settings.updatedAt" relative numeric="auto" title />. The
        <code>RUNNER_*</code> configuration of the server no longer counts for these limits.
      </p>
      <p v-else>
        All values still come from the <code>RUNNER_*</code> configuration of the server. The first
        change saves all of them here, and the configuration no longer counts from then on.
      </p>
    </div>
    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />

    <section class="space-y-4" aria-labelledby="runner-capacity">
      <h2 id="runner-capacity" class="font-semibold text-highlighted">Capacity</h2>
      <UFormField
        label="Runners at once"
        name="maxConcurrent"
        help="How many turns and Test Runs can work at the same time. The others wait in line, first come, first served."
      >
        <UInput
          v-model.number="draft.maxConcurrent"
          type="number"
          class="w-40"
          :ui="{ trailing: 'pointer-events-none text-xs text-muted' }"
        >
          <template #trailing>runners</template>
        </UInput>
      </UFormField>
      <UAlert
        color="warning"
        variant="subtle"
        icon="i-lucide-container"
        title="There can be up to twice as many containers"
        :ui="{ title: 'text-highlighted', description: 'text-default' }"
        :description="`When the agent starts a Test Run while all runners are busy, that Test Run shares the place of its turn, in a container of its own. ${containerLimit} Size the server for that.`"
      />
    </section>

    <section class="space-y-4" aria-labelledby="runner-timeouts">
      <h2 id="runner-timeouts" class="font-semibold text-highlighted">Time limits</h2>
      <p class="text-sm text-muted">
        Such as 45 s, 15 min or 1 h 30 min, and at most 8 hours. Waiting for a runner does not
        count.
      </p>
      <UFormField
        label="Longest turn"
        name="turnTimeoutSeconds"
        help="A turn in a Chat Thread that takes longer is stopped and fails."
      >
        <UInput v-model="draft.turnTimeoutSeconds" autocomplete="off" class="w-40" />
      </UFormField>
      <UFormField
        label="Longest Test Run"
        name="runTimeoutSeconds"
        help="A Test Run that takes longer is stopped. Results until then are kept."
      >
        <UInput v-model="draft.runTimeoutSeconds" autocomplete="off" class="w-40" />
      </UFormField>
      <UFormField
        label="Idle runner"
        name="idleTimeoutSeconds"
        help="A runner that does nothing for this long is removed, which makes room for others."
      >
        <UInput v-model="draft.idleTimeoutSeconds" autocomplete="off" class="w-40" />
      </UFormField>
    </section>

    <section class="space-y-4" aria-labelledby="runner-prompt">
      <h2 id="runner-prompt" class="font-semibold text-highlighted">Each prompt</h2>
      <UFormField
        label="Calls to the model"
        name="maxPromptTurns"
        help="The agent stops after this many calls. The user can send another prompt to go on."
      >
        <UInput
          v-model.number="draft.maxPromptTurns"
          type="number"
          class="w-40"
          :ui="{ trailing: 'pointer-events-none text-xs text-muted' }"
        >
          <template #trailing>calls</template>
        </UInput>
      </UFormField>
      <UFormField
        label="Budget"
        name="maxPromptBudgetUsd"
        help="The agent stops when a prompt has cost this much by the estimate of Claude Code, which can be a guess for models without a list price. 0 sets no budget."
      >
        <UInput
          v-model.number="draft.maxPromptBudgetUsd"
          type="number"
          step="any"
          class="w-40"
          :ui="{ trailing: 'pointer-events-none text-xs text-muted' }"
        >
          <template #trailing>US dollars</template>
        </UInput>
      </UFormField>
    </section>

    <div v-if="mayUpdate" class="flex gap-2">
      <UButton type="submit" label="Save" :loading="saving" :disabled="!hasChanges" />
      <UButton
        v-if="hasChanges"
        label="Discard changes"
        color="neutral"
        variant="outline"
        :disabled="saving"
        @click="handleReset"
      />
    </div>
    <p v-else class="text-sm text-muted">Your role does not allow changing these limits.</p>
    <UnsavedChangesGuard :has-changes="hasChanges" />
  </UForm>
</template>
