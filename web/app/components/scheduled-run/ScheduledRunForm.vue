<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { describeError, formErrors } from '~/api/api-error'

/** Creates a Scheduled Run, or edits `schedule` when there is one. */
const props = defineProps<{ presets: RunPreset[]; schedule?: ScheduledRun }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()

/** The API's limit, see api/project/v1/scheduled_run.proto. */
const cronLength = 200

// The API decides which expressions are valid and words the refusal.
const schema = v.object({
  name: nameSchema,
  runPresetId: v.pipe(v.string(), v.nonEmpty('Choose a Run Preset')),
  cron: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter when it runs'),
    v.maxLength(cronLength, `Use at most ${cronLength} characters`),
  ),
  timeZone: v.pipe(v.string(), v.nonEmpty('Choose a time zone')),
})
type ScheduleInput = v.InferOutput<typeof schema>

const toast = useToast()
const { profile } = useSession()
const { createSchedule, updateSchedule } = useScheduledRuns()

const draft = reactive<ScheduleInput>({ name: '', runPresetId: '', cron: '', timeZone: '' })
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

watch(open, (isOpen) => {
  if (!isOpen) return
  failure.value = undefined
  const { schedule, presets } = props
  Object.assign(draft, {
    name: schedule?.name ?? '',
    runPresetId: schedule?.runPresetId ?? (presets.length === 1 ? presets[0]?.id : ''),
    cron: schedule?.cron ?? commonSchedules[1]?.cron,
    timeZone: schedule?.timeZone ?? ownTimeZone(),
  })
})

const presetItems = computed(() =>
  props.presets.map(({ id, name }) => ({ value: id, label: name })),
)
const timeZones = computed(() => [
  ...new Set([...(props.schedule ? [props.schedule.timeZone] : []), ...timeZoneChoices()]),
])

/** Whose rights the Test Runs have, as saving changes that. */
const ownership = computed(() => {
  const { schedule } = props
  if (!schedule) return 'Its Test Runs use your permission.'
  if (schedule.owner?.userId === profile.value?.id)
    return 'Its Test Runs keep using your permission.'
  const now = schedule.owner?.name ?? 'an account that was deleted'
  return `Its Test Runs use the permission of ${now}. After saving, they use yours.`
})

async function handleSubmit({ data }: FormSubmitEvent<ScheduleInput>) {
  failure.value = undefined
  saving.value = true
  try {
    const { schedule } = props
    const { name } = schedule ? await updateSchedule(schedule.id, data) : await createSchedule(data)
    toast.add({ title: schedule ? `Saved ${name}` : `Created ${name}`, color: 'success' })
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error, scheduledRunErrors)
    return
  } finally {
    saving.value = false
  }
  open.value = false
  emit('saved')
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="schedule ? `Edit ${schedule.name}` : 'New Scheduled Run'"
    description="Launches a Run Preset again and again, with the browser in the background."
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="scheduled-run-form"
        ref="form"
        :schema="schema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Name" name="name">
          <UInput
            v-model="draft.name"
            autocomplete="off"
            placeholder="Regression on stg"
            class="w-full"
          />
        </UFormField>
        <UFormField
          label="Run Preset"
          name="runPresetId"
          help="Traces, videos and screenshots are always recorded, whatever the Run Preset says."
        >
          <USelect
            v-model="draft.runPresetId"
            :items="presetItems"
            icon="i-lucide-bookmark"
            placeholder="Choose one"
            class="w-full"
          />
        </UFormField>

        <UFormField
          label="When"
          name="cron"
          help="A cron expression: minute, hour, day of the month, month and day of the week."
        >
          <UInput
            v-model="draft.cron"
            autocomplete="off"
            spellcheck="false"
            class="w-full"
            :ui="{ base: 'font-mono' }"
          />
        </UFormField>
        <div role="group" aria-label="Common choices" class="flex flex-wrap gap-1.5">
          <UButton
            v-for="{ label, cron } in commonSchedules"
            :key="cron"
            :label="label"
            size="xs"
            color="neutral"
            variant="outline"
            :aria-pressed="draft.cron === cron"
            active-variant="subtle"
            :active="draft.cron === cron"
            @click="draft.cron = cron"
          />
        </div>
        <UFormField label="Time zone" name="timeZone">
          <USelectMenu
            v-model="draft.timeZone"
            :items="timeZones"
            virtualize
            icon="i-lucide-globe"
            :search-input="{ placeholder: 'Find a time zone' }"
            class="w-full"
          />
        </UFormField>
        <ScheduledRunPreview :schedule="{ cron: draft.cron, timeZone: draft.timeZone }" />

        <ul class="list-disc space-y-1 ps-4 text-sm text-muted">
          <li>While its previous Test Run is still going on, a time is skipped.</li>
          <li>If the platform was down, one Test Run makes up for all missed times.</li>
          <li>{{ ownership }}</li>
        </ul>
      </UForm>
    </template>
    <template #footer>
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton
        type="submit"
        form="scheduled-run-form"
        :label="schedule ? 'Save' : 'Create'"
        :loading="saving"
      />
    </template>
  </USlideover>
</template>
