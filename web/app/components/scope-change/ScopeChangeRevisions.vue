<script setup lang="ts">
/** Every revision of the Agreed Scope of a review, the original first. */
const props = defineProps<{ reviewId: string }>()

const { projectId, listAgreements } = useScopeChanges()

const {
  data: agreements,
  error,
  refresh,
} = useAsyncData(`acceptance-agreements-${projectId}-${props.reviewId}`, () =>
  listAgreements(props.reviewId),
)
</script>

<template>
  <RequestError
    v-if="error"
    title="The revisions could not load"
    :error="error"
    @retry="refresh()"
  />
  <p v-else-if="!agreements" role="status">Loading revisions…</p>
  <ScopeChangeRevisionList v-else :agreements="agreements" />
</template>
