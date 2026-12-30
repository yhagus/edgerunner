<script setup lang="ts">
/** Which delivery speaks for each requirement in the combined figures. */
defineProps<{ requirements: OverviewRequirement[]; reviews: OverviewReview[] }>()

const headingId = useId()
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <h2 :id="headingId" class="font-semibold text-highlighted">Counted requirements</h2>
    <div class="overflow-x-auto">
      <table class="w-full text-left text-sm" :aria-labelledby="headingId">
        <thead class="text-muted">
          <tr class="border-b border-default">
            <th scope="col" class="py-2 pr-4 font-medium">Requirement</th>
            <th scope="col" class="py-2 pr-4 font-medium">Priority</th>
            <th scope="col" class="py-2 pr-4 font-medium">Counted from</th>
            <th scope="col" class="py-2 pr-4 font-medium">Delivery Status</th>
            <th scope="col" class="py-2 font-medium">Outcome</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="requirement in requirements"
            :key="`${requirement.requirementId}-${requirement.reviewId}`"
            class="border-b border-default"
          >
            <th scope="row" class="py-2 pr-4 font-normal wrap-anywhere">
              <span class="font-mono">{{ requirement.reference }}</span> {{ requirement.title }}
            </th>
            <td class="py-2 pr-4">
              <BusinessRequirementPriority :priority="requirement.priority" />
            </td>
            <td class="py-2 pr-4">{{ reviewNames([requirement.reviewId], reviews) }}</td>
            <td class="py-2 pr-4">
              <VerificationBadge :labels="deliveryStatuses" :value="requirement.deliveryStatus" />
            </td>
            <td class="py-2">
              <VerificationBadge :labels="requirementOutcomes" :value="requirement.outcome" />
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
