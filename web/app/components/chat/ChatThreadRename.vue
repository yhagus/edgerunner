<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'

const props = defineProps<{ title: string; rename: (title: string) => Promise<void> }>()
const open = defineModel<boolean>('open', { required: true })

const schema = v.object({ title: v.pipe(chatTitleSchema, v.nonEmpty('Enter a title')) })
type TitleInput = v.InferOutput<typeof schema>

const draft = reactive<TitleInput>({ title: '' })
const { dialog, failure, saving, submit } = useSaveForm({ open })

watch(open, (isOpen) => {
  if (!isOpen) return
  draft.title = props.title
})

async function handleSubmit({ data }: FormSubmitEvent<TitleInput>) {
  await submit(async () => {
    await props.rename(data.title)
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    title="Rename Chat Thread"
    :ui="{ content: 'max-w-md', footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="chat-thread-rename"
        ref="form"
        :schema="schema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Title" name="title">
          <UInput v-model="draft.title" autocomplete="off" autofocus class="w-full" />
        </UFormField>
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
      <UButton type="submit" form="chat-thread-rename" label="Save" :loading="saving" />
    </template>
  </UModal>
</template>
