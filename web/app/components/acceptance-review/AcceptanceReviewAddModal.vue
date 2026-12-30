<script setup lang="ts">
/** Copies requirements into a draft, from the library or an earlier review. */
const props = defineProps<{ review: AcceptanceReview }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ added: [review: AcceptanceReview] }>()

const fromLibrary = 'library'
/** The most that the API lists at once. */
const listLimit = 100

const toast = useToast()
const { projectId, listReviews, readReview, addRequirements } = useAcceptanceReviews()
const { listRequirements } = useBusinessRequirements()

const source = ref(fromLibrary)
const search = ref('')
const searchText = useSearchText(
  () => search.value,
  (text) => (search.value = text ?? ''),
)
const chosen = ref<string[]>([])

const { data: reviews, error: reviewsError } = useAsyncData(
  `acceptance-review-add-sources-${projectId}`,
  () => listReviews({ page: 1, limit: listLimit }),
)
const sourceItems = computed(() => [
  { value: fromLibrary, label: 'Requirement library' },
  ...(reviews.value?.items ?? [])
    .filter(({ id }) => id !== props.review.id)
    .map(({ id, name }) => ({ value: id, label: name })),
])

const {
  data: offered,
  error,
  refresh,
} = useAsyncData(
  `acceptance-review-add-${props.review.id}`,
  async () => {
    if (source.value === fromLibrary) {
      const { items, total } = await listRequirements({
        search: search.value || undefined,
        page: 1,
        limit: listLimit,
      })
      return { total, requirements: items.map((item) => ({ ...item, requirementId: item.id })) }
    }
    const { scope } = await readReview(source.value)
    return { total: scope.requirements.length, requirements: scope.requirements }
  },
  { watch: [source, search] },
)

const present = computed(
  () => new Set(props.review.scope.requirements.map(({ requirementId }) => requirementId)),
)
const addable = computed(() =>
  (offered.value?.requirements ?? []).filter(
    ({ requirementId }) => !present.value.has(requirementId),
  ),
)

// A previous review starts with all of its scope chosen. Choices from the
// library stay while the search changes.
watch(source, () => (chosen.value = []))
watch(offered, () => {
  if (source.value !== fromLibrary) {
    chosen.value = addable.value.map(({ requirementId }) => requirementId)
  }
})

function toggle(requirementId: string, isChosen: boolean) {
  chosen.value = isChosen
    ? [...chosen.value, requirementId]
    : chosen.value.filter((id) => id !== requirementId)
}

const { failure, form, saving, submit, dialog } = useSaveForm({
  open,
  errorMessages: reviewErrorMessages,
})

async function handleSubmit() {
  await submit(async () => {
    const selection =
      source.value === fromLibrary
        ? { requirementIds: chosen.value }
        : selectionFrom(
            source.value,
            [...chosen.value, ...present.value],
            (offered.value?.requirements ?? []).map(({ requirementId }) => requirementId),
          )
    const added = await addRequirements(props.review.id, {
      draftVersion: props.review.draftVersion,
      ...selection,
    })
    emit('added', added)
    toast.add({ title: 'Added to the draft', color: 'success' })
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    title="Add requirements"
    description="They are copied, so that later edits to the source leave this review alone."
  >
    <template #body>
      <UForm ref="form" :state="{}" class="space-y-4" @submit="handleSubmit">
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Choose from">
          <USelect v-model="source" :items="sourceItems" class="w-72" />
        </UFormField>
        <UInput
          v-if="source === fromLibrary"
          v-model="searchText"
          type="search"
          icon="i-lucide-search"
          placeholder="Find a reference or title"
          aria-label="Reference or title"
          class="w-72"
        />
        <RequestError
          v-if="error || reviewsError"
          title="The requirements could not load"
          :error="error ?? reviewsError"
          @retry="refresh()"
        />
        <p v-else-if="!offered" role="status">Loading requirements…</p>
        <p v-else-if="offered.requirements.length === 0" class="text-sm text-muted">
          No requirements found.
        </p>
        <fieldset v-else class="max-h-80 space-y-2 overflow-y-auto">
          <legend class="sr-only">Requirements</legend>
          <UCheckbox
            v-for="requirement in offered.requirements"
            :key="requirement.requirementId"
            :label="`${requirement.reference} ${requirement.title}`"
            :description="
              present.has(requirement.requirementId) ? 'Already in this draft' : undefined
            "
            :disabled="present.has(requirement.requirementId)"
            :model-value="
              present.has(requirement.requirementId) || chosen.includes(requirement.requirementId)
            "
            @update:model-value="(value) => toggle(requirement.requirementId, value === true)"
          />
        </fieldset>
        <p v-if="offered && offered.total > offered.requirements.length" class="text-sm text-muted">
          Showing {{ offered.requirements.length }} of {{ offered.total }}. Search to narrow them.
        </p>
        <UButton
          type="submit"
          label="Add to draft"
          :loading="saving"
          :disabled="!offered || (source === fromLibrary && chosen.length === 0)"
        />
      </UForm>
    </template>
  </UModal>
</template>
