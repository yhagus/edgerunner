<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Creates a Project, or edits `project` when there is one. */
const props = defineProps<{ project?: Schemas['ProjectView'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()

// The API's limits, see api/project/v1/project.proto.
const slugLength = { min: 2, max: 50 }
const descriptionLength = 2000

const schema = v.object({
  name: nameSchema,
  slug: v.pipe(
    slugSchema(slugLength.max),
    v.minLength(slugLength.min, `Use at least ${slugLength.min} characters`),
  ),
  description: v.pipe(
    v.string(),
    v.trim(),
    v.maxLength(descriptionLength, `Use at most ${descriptionLength} characters`),
  ),
})
type ProjectInput = v.InferOutput<typeof schema>

const api = useApi()
const toast = useToast()

const draft = reactive<ProjectInput>({ name: '', slug: '', description: '' })
/** A new Project's short name follows its name until the user types another. */
const slugFollowsName = ref(true)
const { dialog, failure, saving, submit } = useSaveForm({
  open,
  errorMessages: { PROJECT_SLUG_TAKEN: 'Another Project already has this short name.' },
})

watch(open, (isOpen) => {
  if (!isOpen) return
  slugFollowsName.value = !props.project
  Object.assign(draft, {
    name: props.project?.name ?? '',
    slug: props.project?.slug ?? '',
    description: props.project?.description ?? '',
  })
})

function handleNameChange(name: string) {
  draft.name = name
  if (slugFollowsName.value) draft.slug = slugOf(name, slugLength.max)
}

function handleSlugChange(slug: string) {
  draft.slug = slug
  slugFollowsName.value = false
}

async function handleSubmit({ data }: FormSubmitEvent<ProjectInput>) {
  await submit(async () => {
    const { id, name } = await save(data)
    if (props.project) toast.add({ title: `Saved ${name}`, color: 'success' })
    else announceCreated(id, name)
    open.value = false
    emit('saved')
  })
}

/** The new Project may be on another page of the list, so this leads to it. */
function announceCreated(id: string, name: string) {
  toast.add({
    title: `Created ${name}`,
    color: 'success',
    actions: [
      { label: 'Open Project', to: `/projects/${id}`, color: 'neutral', variant: 'outline' },
    ],
  })
}

function save(body: ProjectInput) {
  if (!props.project) return unwrap(api.POST('/api/v1/projects', { body }))
  const path = { id: props.project.id }
  return unwrap(api.PATCH('/api/v1/projects/{id}', { params: { path }, body }))
}
</script>

<template>
  <USlideover
    v-model:open="open"
    v-bind="dialog"
    :title="project ? `Edit ${project.name}` : 'Create Project'"
    description="One product under test, with its Tracked Repositories and QA Assets."
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="project-form"
        ref="form"
        :schema="schema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Name" name="name">
          <UInput
            :model-value="draft.name"
            autocomplete="off"
            placeholder="Rights Engine"
            class="w-full"
            @update:model-value="handleNameChange"
          />
        </UFormField>
        <UFormField
          label="Short name"
          name="slug"
          help="Identifies the Project. Lower-case letters, digits and hyphens."
        >
          <UInput
            :model-value="draft.slug"
            autocomplete="off"
            spellcheck="false"
            placeholder="rights-engine"
            class="w-full"
            :ui="{ base: 'font-mono' }"
            @update:model-value="handleSlugChange"
          />
        </UFormField>
        <UFormField label="Description" name="description" hint="Optional">
          <UTextarea v-model="draft.description" :rows="3" autoresize class="w-full" />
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
        form="project-form"
        :label="project ? 'Save' : 'Create'"
        :loading="saving"
      />
    </template>
  </USlideover>
</template>
