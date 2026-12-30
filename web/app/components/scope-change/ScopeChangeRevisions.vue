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

const items = computed(() =>
  (agreements.value ?? []).map((agreement) => ({
    value: String(agreement.revision),
    label: agreement.revision === 1 ? 'Revision 1, original' : `Revision ${agreement.revision}`,
    agreement,
  })),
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
  <UAccordion v-else :items="items" type="multiple">
    <template #body="{ item }">
      <div class="space-y-4">
        <p class="text-sm text-muted">
          Entered by {{ item.agreement.confirmedBy.name }},
          <NuxtTime
            :datetime="item.agreement.confirmedAt"
            date-style="medium"
            time-style="short"
          />.
        </p>
        <AcceptanceReviewScope :scope="item.agreement.scope" />
      </div>
    </template>
  </UAccordion>
</template>
