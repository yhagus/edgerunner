<script setup lang="ts">
import { apiErrorOf, describeError, formErrors } from '~/api/api-error'

/** Edits the text of one file. Every save is a commit. */
const props = defineProps<{ file: GitFile }>()

const toast = useToast()
const { createFile, linkTo, readFile, updateFile } = useQaAssets()
const { path } = props.file

/** What is in the latest version as far as the editor knows. */
const saved = shallowRef({ content: props.file.content, version: props.file.sha })
const draft = ref(props.file.content)
const message = ref('')
const hasChanges = computed(() => draft.value !== saved.value.content)

const saving = ref(false)
const failure = ref<string>()
const contentError = ref<string>()

/** Somebody else, or the agent, changed or deleted the file meanwhile. */
type Conflict = { kind: 'changed'; version: string } | { kind: 'deleted' }
const conflict = shallowRef<Conflict>()

const conflictText = computed(() =>
  conflict.value?.kind === 'deleted'
    ? {
        title: 'Somebody deleted this file while you were editing it',
        description: 'Your text is still here, but not saved.',
        action: 'Create the file again with my text',
      }
    : {
        title: 'Somebody changed this file while you were editing it',
        description:
          'Your text is still here, but not saved. Saving it replaces the other version, which stays in the history.',
        action: 'Save my text anyway',
      },
)

async function handleSave() {
  if (conflict.value || !hasChanges.value) return
  await save(saved.value.version)
}

async function handleSaveAnyway() {
  if (!conflict.value) return
  await save(conflict.value.kind === 'changed' ? conflict.value.version : undefined)
}

/** Replaces the given version of the file. Without one, creates the file. */
async function save(version: string | undefined) {
  if (saving.value) return
  saving.value = true
  failure.value = undefined
  contentError.value = undefined
  const content = draft.value
  const change = { path, content, message: message.value }
  try {
    const { version: newVersion } = version
      ? await updateFile({ ...change, version })
      : await createFile(change)
    saved.value = { content, version: newVersion }
    message.value = ''
    conflict.value = undefined
    toast.add({ title: `Saved ${path}`, color: 'success' })
  } catch (error) {
    conflict.value = undefined
    if (apiErrorOf(error)?.code === 'QA_ASSET_CHANGED') return await findConflict()
    contentError.value = formErrors(error).find(({ name }) => name === 'content')?.message
    failure.value = describeError(error, qaAssetErrors)
  } finally {
    saving.value = false
  }
}

async function findConflict() {
  try {
    const { sha } = await readFile({ path })
    conflict.value = { kind: 'changed', version: sha }
  } catch (error) {
    const isGone = apiErrorOf(error)?.code === 'GIT_PATH_NOT_FOUND'
    if (isGone) conflict.value = { kind: 'deleted' }
    else failure.value = describeError(error, qaAssetErrors)
  }
}

async function discardText() {
  draft.value = saved.value.content
  // Lets UnsavedChangesGuard see that nothing is left to lose.
  await nextTick()
  await navigateTo(linkTo({ path }))
}

defineShortcuts({ meta_s: { usingInput: true, handler: handleSave } })
</script>

<template>
  <div class="flex items-center gap-2 border-b border-default px-3 py-1.5">
    <h2 class="min-w-0 flex-1 font-mono text-xs wrap-anywhere text-highlighted">{{ path }}</h2>
    <UButton
      icon="i-lucide-x"
      color="neutral"
      variant="ghost"
      aria-label="Close the editor"
      :to="linkTo({ path })"
    />
  </div>
  <form class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-3" @submit.prevent="handleSave">
    <UAlert
      v-if="conflict"
      role="alert"
      color="warning"
      variant="subtle"
      icon="i-lucide-git-merge-conflict"
      :title="conflictText.title"
      :description="conflictText.description"
      class="shrink-0"
      :ui="{ title: 'text-highlighted', description: 'text-default', actions: 'flex-wrap' }"
    >
      <template #actions>
        <UButton
          :label="conflictText.action"
          color="neutral"
          :loading="saving"
          @click="handleSaveAnyway"
        />
        <UButton
          label="See what changed"
          color="neutral"
          variant="outline"
          trailing-icon="i-lucide-external-link"
          :to="linkTo({ view: 'commits', path })"
          target="_blank"
        />
        <UButton
          label="Discard my text"
          color="neutral"
          variant="outline"
          :disabled="saving"
          @click="discardText"
        />
      </template>
    </UAlert>
    <UAlert
      v-if="failure"
      role="alert"
      color="error"
      variant="subtle"
      :title="failure"
      class="shrink-0"
    />
    <CodeEditor
      v-model="draft"
      :label="`Content of ${path}`"
      :path="path"
      :max-bytes="maxAssetBytes"
      :error="contentError"
    />
    <div class="flex shrink-0 items-end gap-2">
      <QaAssetMessageField v-model="message" :placeholder="`Update ${path}`" class="flex-1" />
      <UButton
        type="submit"
        label="Save"
        :disabled="!hasChanges || conflict !== undefined"
        :loading="saving"
      />
    </div>
    <UnsavedChangesGuard :has-changes="hasChanges" />
  </form>
</template>
