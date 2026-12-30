<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** Selects the review, Business Area and testing focus of a Chat Thread. */
const props = defineProps<{ threadId: string; focus?: AcceptanceFocus }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()

const { saveFocus, clearFocus } = useAcceptanceAssistance()
const { projectId, listReviews, readReview } = useAcceptanceReviews()

/** The area select has no empty value, so all areas need one. */
const allAreas = 'all'
const reviewId = ref(props.focus?.reviewId)
const areaId = ref(
  props.focus?.businessAreaInScope ? props.focus.businessAreaId || allAreas : allAreas,
)
const testingFocus = ref(props.focus?.testingFocus ?? '')

const { data: reviews, error: reviewsError } = useAsyncData(
  `focus-reviews-${projectId}`,
  async () => (await listReviews({ page: 1, limit: 100 })).items,
)
const reviewItems = computed(() =>
  (reviews.value ?? [])
    .filter(({ status }) => status === 'confirmed')
    .map(({ id, name }) => ({ value: id, label: name })),
)

const { data: review, error: reviewError } = useAsyncData(
  `focus-review-${projectId}-${props.threadId}`,
  async () => (reviewId.value ? readReview(reviewId.value) : undefined),
  { watch: [reviewId] },
)
const areaItems = computed(() => [
  { value: allAreas, label: 'All Business Areas' },
  ...areasOfScope(review.value?.scope.requirements ?? []).map(({ id, name }) => ({
    value: id,
    label: name,
  })),
])

function selectReview(id: string) {
  reviewId.value = id
  areaId.value = allAreas
}

/** What the focus authorizes to check is kept only once the scope is known. */
const isScopeLoading = computed(
  () => reviewId.value !== undefined && review.value?.id !== reviewId.value,
)

const problem = ref<string>()
const isSaving = ref(false)

async function save(change: () => Promise<unknown>) {
  problem.value = undefined
  isSaving.value = true
  try {
    await change()
    emit('changed')
    open.value = false
  } catch (failure) {
    problem.value = describeError(failure, coverageErrorMessages)
  } finally {
    isSaving.value = false
  }
}

function handleSubmit() {
  const id = reviewId.value
  if (!id) {
    problem.value = 'Select an Acceptance Review.'
    return
  }
  const selection = {
    reviewId: id,
    businessAreaId: areaId.value === allAreas ? '' : areaId.value,
  }
  void save(() =>
    saveFocus(props.threadId, {
      ...selection,
      testingFocus: testingFocus.value,
      checkCriterionIds: keptCheckIds(
        props.focus,
        selection,
        review.value?.scope.requirements ?? [],
      ),
    }),
  )
}
</script>

<template>
  <UModal
    v-model:open="open"
    title="Acceptance focus"
    description="Only you see this selection. The agent reads the current Agreed Scope at each request."
  >
    <template #body>
      <form class="space-y-4" novalidate @submit.prevent="handleSubmit">
        <UAlert v-if="problem" role="alert" color="error" variant="subtle" :title="problem" />
        <RequestError
          v-if="reviewsError || reviewError"
          title="The Acceptance Reviews could not load"
          :error="reviewsError ?? reviewError"
        />
        <UFormField
          label="Acceptance Review"
          help="Only reviews with a confirmed Agreed Scope can be selected."
        >
          <USelect
            :model-value="reviewId"
            :items="reviewItems"
            placeholder="Select a review"
            class="w-full"
            @update:model-value="selectReview"
          />
        </UFormField>
        <UFormField label="Business Area">
          <USelect v-model="areaId" :items="areaItems" class="w-full" />
        </UFormField>
        <UFormField label="Testing focus" hint="Optional">
          <UTextarea
            v-model="testingFocus"
            :maxlength="testingFocusLength"
            autoresize
            :rows="2"
            class="w-full"
          />
        </UFormField>
        <div class="flex flex-wrap justify-end gap-2">
          <UButton
            v-if="focus"
            label="Clear selection"
            color="neutral"
            variant="ghost"
            :disabled="isSaving"
            @click="save(() => clearFocus(threadId))"
          />
          <UButton
            type="submit"
            label="Save focus"
            :loading="isSaving"
            :disabled="isScopeLoading"
          />
        </div>
      </form>
    </template>
  </UModal>
</template>
