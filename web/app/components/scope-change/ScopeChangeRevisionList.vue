<script setup lang="ts">
import type { Schemas } from '~/api/api-client'

/** The revisions of an Agreed Scope, each with who entered it. */
const props = defineProps<{ agreements: Schemas['AcceptanceAgreement'][] }>()

const items = computed(() =>
  props.agreements.map((agreement) => ({
    value: String(agreement.revision),
    label: agreement.revision === 1 ? 'Revision 1, original' : `Revision ${agreement.revision}`,
    agreement,
  })),
)
</script>

<template>
  <UAccordion :items="items" type="multiple">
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
