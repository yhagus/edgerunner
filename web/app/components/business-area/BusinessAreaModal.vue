<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'

/** Adds a Business Area, or renames the one given. */
const props = defineProps<{ area: BusinessArea | undefined }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()

/** The API's limit, see api/project/v1/business_requirement.proto. */
const nameLength = 100

const schema = v.object({
  name: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter a name'),
    v.maxLength(nameLength, `Use at most ${nameLength} characters`),
  ),
})

const { createArea, renameArea } = useBusinessRequirements()

const draft = reactive({ name: '' })
const { dialog, failure, saving, submit } = useSaveForm({
  open,
  errorMessages: { BUSINESS_AREA_NAME_TAKEN: 'This Project already has an area with that name.' },
})

watch(open, (isOpen) => {
  if (isOpen) draft.name = props.area?.name ?? ''
})

async function handleSubmit({ data: { name } }: FormSubmitEvent<v.InferOutput<typeof schema>>) {
  await submit(async () => {
    await (props.area ? renameArea(props.area.id, name) : createArea(name))
    emit('saved')
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    :title="area ? 'Rename Business Area' : 'New Business Area'"
    description="A part of the business, such as order fulfilment or billing."
    :ui="{ content: 'max-w-md', footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="business-area-form"
        ref="form"
        :schema="schema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Name" name="name">
          <UInput v-model="draft.name" autofocus autocomplete="off" class="w-full" />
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
      <UButton
        type="submit"
        form="business-area-form"
        :label="area ? 'Rename' : 'Add area'"
        :loading="saving"
      />
    </template>
  </UModal>
</template>
