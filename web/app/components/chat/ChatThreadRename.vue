<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { describeError, formErrors } from '~/api/api-error'

const props = defineProps<{ title: string; rename: (title: string) => Promise<void> }>()
const open = defineModel<boolean>('open', { required: true })

const schema = v.object({ title: v.pipe(chatTitleSchema, v.nonEmpty('Enter a title')) })
type TitleInput = v.InferOutput<typeof schema>

const draft = reactive<TitleInput>({ title: '' })
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

watch(open, (isOpen) => {
  if (!isOpen) return
  failure.value = undefined
  draft.title = props.title
})

async function handleSubmit({ data }: FormSubmitEvent<TitleInput>) {
  failure.value = undefined
  saving.value = true
  try {
    await props.rename(data.title)
    open.value = false
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal
    v-model:open="open"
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
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton type="submit" form="chat-thread-rename" label="Save" :loading="saving" />
    </template>
  </UModal>
</template>
