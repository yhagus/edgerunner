<script setup lang="ts">
/**
 * Lets the user edit, select and reject the pending suggestions of an import.
 * Only the selected ones reach the draft review.
 */
const suggestionImport = defineModel<AcceptanceImport>({ required: true })

const { projectId, applyImport, rejectSuggestions } = useAcceptanceImports()
const { listReviews, readReview } = useAcceptanceReviews()
const { can } = useProjectPermissions()
const toast = useToast()

/** The review pickers of User Acceptance offer the first hundred. */
const {
  data: reviews,
  error: reviewsError,
  refresh: reloadReviews,
} = useAsyncData(`acceptance-import-reviews-${projectId}`, () =>
  listReviews({ page: 1, limit: 100 }),
)
const draftItems = computed(() =>
  (reviews.value?.items ?? [])
    .filter(({ status }) => status === 'draft')
    .map(({ id, name }) => ({ value: id, label: name })),
)

const state = reactive({
  reviewId: '',
  suggestions: suggestionInputs(suggestionImport.value.suggestions),
})
watch(suggestionImport, ({ suggestions }) => {
  state.suggestions = suggestionInputs(suggestions, state.suggestions)
})

const hasChanges = computed(
  () =>
    JSON.stringify(state.suggestions) !==
    JSON.stringify(suggestionInputs(suggestionImport.value.suggestions)),
)
const selectedCount = computed(
  () => state.suggestions.filter(({ isSelected }) => isSelected).length,
)
const decided = computed(() =>
  suggestionImport.value.suggestions.filter(({ status }) => status !== 'pending'),
)
const mayApply = computed(() => can('user_acceptance:update'))

const { form, saving, failure, submit } = useSaveForm({
  errorMessages: importErrorMessages,
  fieldErrors: (error) => applyErrors(error, state.suggestions),
})

/** Each form entry with the suggestion it edits. */
const rows = computed(() =>
  state.suggestions.flatMap((input) => {
    const suggestion = suggestionImport.value.suggestions.find(
      ({ id }) => id === input.suggestionId,
    )
    return suggestion ? [{ input, suggestion }] : []
  }),
)

async function handleApply() {
  await submit(async () => {
    const { reviewId } = state
    // Applying only adds to the draft, so the version of this moment will do.
    const { draftVersion } = await readReview(reviewId)
    const count = selectedCount.value
    suggestionImport.value = await applyImport(suggestionImport.value.id, {
      reviewId,
      draftVersion,
      ...applySelection(state.suggestions),
    })
    toast.add({
      title: `Added ${count} to the draft review`,
      color: 'success',
      actions: [{ label: 'Open review', to: reviewLink(projectId, reviewId) }],
    })
  })
}

async function handleReject(suggestionId: string) {
  await submit(async () => {
    suggestionImport.value = await rejectSuggestions(suggestionImport.value.id, [suggestionId])
  })
}
</script>

<template>
  <div class="space-y-4">
    <div class="space-y-1">
      <h2 class="text-lg font-semibold text-highlighted">Review suggestions</h2>
      <p class="text-sm text-muted">
        Edit and select what belongs in the draft. Adding confirms no scope and records no results.
      </p>
    </div>

    <UForm ref="form" :schema="applySchema" :state="state" class="space-y-4" @submit="handleApply">
      <AcceptanceImportSuggestionCard
        v-for="({ input, suggestion }, index) in rows"
        :key="input.suggestionId"
        :model-value="input"
        :suggestion="suggestion"
        :name="`suggestions.${index}`"
        :disabled="saving"
        @update:model-value="(next: SuggestionInput) => (state.suggestions[index] = next)"
        @reject="handleReject(input.suggestionId)"
      />

      <p v-if="state.suggestions.length === 0" class="text-sm text-muted">
        Every suggestion is decided.
      </p>
      <div v-else-if="mayApply" class="space-y-3 rounded-md border border-default p-3">
        <RequestError
          v-if="reviewsError"
          title="The Acceptance Reviews could not load"
          :error="reviewsError"
          @retry="reloadReviews()"
        />
        <UFormField label="Draft review" name="reviewId">
          <USelect
            v-model="state.reviewId"
            :items="draftItems"
            placeholder="Choose one"
            class="w-full max-w-sm"
          />
        </UFormField>
        <p v-if="reviews && draftItems.length === 0" class="text-sm text-muted">
          There is no draft review.
          <ULink :to="`${reviewsLink(projectId)}/new`" class="text-primary">Create one</ULink>.
        </p>
        <UButton
          type="submit"
          :label="`Add ${selectedCount} to the draft`"
          :loading="saving"
          :disabled="selectedCount === 0"
        />
      </div>
      <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
    </UForm>

    <section v-if="decided.length" aria-label="Decided suggestions" class="space-y-1">
      <h3 class="text-sm font-medium">Decided</h3>
      <ul class="space-y-1 text-sm">
        <li v-for="one in decided" :key="one.id" class="wrap-anywhere text-muted">
          {{ one.status === 'applied' ? 'Added' : 'Rejected' }}:
          {{ one.title || one.description }}
        </li>
      </ul>
    </section>
    <UnsavedChangesGuard :has-changes="hasChanges" />
  </div>
</template>
