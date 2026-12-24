<script setup lang="ts">
import type { FormSubmitEvent } from '@nuxt/ui'
import type * as v from 'valibot'
import { apiErrorOf, describeError, formErrors } from '~/api/api-error'

/**
 * Saves the session of the browser of a live Test Run as a Browser Auth State. It has a
 * z-index because it also opens from the full-size view, itself a dialog.
 */
const props = defineProps<{
  run: TestRun
  /** That of the user, while they have control. */
  takeoverId: string | undefined
}>()
const open = defineModel<boolean>('open', { required: true })

const toast = useToast()
const { saveAuthState } = useBrowserAuthStates()

const draft = reactive({ label: '' })
/** The label that another Browser Auth State has already, to ask before replacing that. */
const takenLabel = ref<string>()
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

const isReplacing = computed(() => takenLabel.value === draft.label.trim())

watch(open, (isOpen) => {
  if (!isOpen) return
  draft.label = ''
  takenLabel.value = undefined
  failure.value = undefined
})

async function handleSubmit({
  data: { label },
}: FormSubmitEvent<v.InferOutput<typeof browserAuthStateSchema>>) {
  failure.value = undefined
  saving.value = true
  try {
    await saveAuthState(props.run.id, {
      label,
      replace: isReplacing.value,
      ...(props.takeoverId && { takeoverId: props.takeoverId }),
    })
  } catch (error) {
    if (apiErrorOf(error)?.code === 'BROWSER_AUTH_STATE_LABEL_TAKEN') takenLabel.value = label
    else {
      form.value?.setErrors(formErrors(error))
      failure.value = describeError(error, browserAuthStateErrors)
    }
    return
  } finally {
    saving.value = false
  }
  toast.add({ title: `Saved ${label} for ${props.run.environment.name}`, color: 'success' })
  open.value = false
}
</script>

<template>
  <UModal
    v-model:open="open"
    title="Save Auth State"
    :description="`Test Runs on ${run.environment.name} can then start signed in, as this browser is now. Everyone who may launch Test Runs in this Project can use it.`"
    :dismissible="!saving"
    :ui="{ overlay: 'z-10', content: 'z-10 max-w-md', footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="browser-auth-state-form"
        ref="form"
        :schema="browserAuthStateSchema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField
          label="Label"
          name="label"
          help="The cookies and the storage of the browser are encrypted, and nobody can see them again."
        >
          <UInput
            v-model="draft.label"
            autofocus
            autocomplete="off"
            placeholder="Admin with SSO"
            class="w-full"
          />
        </UFormField>
        <UAlert
          v-if="isReplacing"
          role="alert"
          color="warning"
          variant="subtle"
          :title="`${takenLabel} exists already`"
          description="Replace its session, for example because the login has expired, or enter another label. Run Presets with it use the new session from then on."
          :ui="{ title: 'text-highlighted', description: 'text-default' }"
        />
      </UForm>
    </template>
    <template #footer>
      <UButton
        label="Cancel"
        color="neutral"
        variant="outline"
        :disabled="saving"
        @click="open = false"
      />
      <UButton
        type="submit"
        form="browser-auth-state-form"
        :label="isReplacing ? 'Replace' : 'Save'"
        :loading="saving"
      />
    </template>
  </UModal>
</template>
