<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { apiErrorOf, describeError, formErrors } from '~/api/api-error'

/** Writes a new file. */
const props = defineProps<{ folder?: string }>()

// The API decides which paths are valid and words the refusal.
const schema = v.object({
  path: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter a path'),
    v.maxBytes(maxAssetPathBytes, `Use at most ${maxAssetPathBytes} bytes`),
  ),
  content: v.string(),
  message: v.string(),
})
type NewFile = v.InferOutput<typeof schema>

const toast = useToast()
const { createFile, linkTo } = useQaAssets()

const initialPath = props.folder ? `${props.folder}/` : ''
const draft = reactive<NewFile>({ path: initialPath, content: '', message: '' })
const created = ref(false)
const hasChanges = computed(
  () => !created.value && (draft.path !== initialPath || draft.content !== ''),
)

const saving = ref(false)
const failure = ref<string>()
const contentError = ref<string>()
const form = useTemplateRef('form')

async function handleSubmit({ data }: FormSubmitEvent<NewFile>) {
  if (saving.value) return
  saving.value = true
  failure.value = undefined
  contentError.value = undefined
  try {
    await createFile(data)
  } catch (error) {
    showFailure(error)
    return
  } finally {
    saving.value = false
  }
  created.value = true
  toast.add({ title: `Created ${data.path}`, color: 'success' })
  // Lets UnsavedChangesGuard see that nothing is left to lose.
  await nextTick()
  await navigateTo(linkTo({ path: data.path }))
}

function showFailure(error: unknown) {
  if (apiErrorOf(error)?.code === 'QA_ASSET_PATH_TAKEN') {
    form.value?.setErrors([{ name: 'path', message: qaAssetErrors.QA_ASSET_PATH_TAKEN }])
    return
  }
  const errors = formErrors(error)
  form.value?.setErrors(errors)
  contentError.value = errors.find(({ name }) => name === 'content')?.message
  failure.value = describeError(error, qaAssetErrors)
}

defineShortcuts({ meta_s: { usingInput: true, handler: () => form.value?.submit() } })
</script>

<template>
  <UForm
    ref="form"
    :schema="schema"
    :state="draft"
    class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-3"
    @submit="handleSubmit"
  >
    <h2 class="font-semibold text-highlighted">New file</h2>
    <UAlert
      v-if="failure"
      role="alert"
      color="error"
      variant="subtle"
      :title="failure"
      class="shrink-0"
    />
    <UFormField
      label="Path"
      name="path"
      help="Folders are created as needed, as in tests/browser/checkout.spec.ts."
    >
      <UInput
        v-model="draft.path"
        autofocus
        autocomplete="off"
        spellcheck="false"
        class="w-full max-w-xl"
        :ui="{ base: 'font-mono text-xs' }"
      />
    </UFormField>
    <CodeEditor
      v-model="draft.content"
      label="Content of the new file"
      :path="draft.path"
      :max-bytes="maxAssetBytes"
      :error="contentError"
    />
    <div class="flex shrink-0 items-end gap-2">
      <QaAssetMessageField
        v-model="draft.message"
        :placeholder="`Add ${draft.path || 'the file'}`"
        class="flex-1"
      />
      <UButton type="submit" label="Create file" :loading="saving" />
    </div>
    <UnsavedChangesGuard :has-changes="hasChanges" />
  </UForm>
</template>
