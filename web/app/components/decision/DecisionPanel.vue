<script setup lang="ts">
/** Who is responsible for a review, what they decided, and what that amounts to. */
const props = defineProps<{ review: AcceptanceReview }>()

const { projectId, readDecisions } = useDecisions()

const {
  data: record,
  error,
  refresh,
} = useAsyncData(`decisions-${projectId}-${props.review.id}`, () => readDecisions(props.review.id))
</script>

<template>
  <RequestError
    v-if="error && !record"
    title="The decisions could not load"
    :error="error"
    @retry="refresh()"
  />
  <p v-else-if="!record" role="status">Loading the decisions…</p>
  <div v-else class="space-y-8">
    <DecisionOverall :record="record" />
    <DecisionResponsibilities :review="review" :record="record" @changed="refresh()" />
    <DecisionHistory :record="record" />
  </div>
</template>
