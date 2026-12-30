<script setup lang="ts">
/** Every Acceptance Review with its own figures, and the choice of which to compare. */
defineProps<{ reviews: OverviewReview[]; selectedIds: string[] }>()
const emit = defineEmits<{ select: [reviewId: string, isSelected: boolean] }>()

const projectId = useProject().value.id
const headingId = useId()
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <h2 :id="headingId" class="font-semibold text-highlighted">Deliveries</h2>
    <p class="text-sm text-muted">
      Each delivery line counts a requirement once, from its latest confirmed delivery in Delivery
      Order. Tick deliveries to compare them instead: each ticked line counts through the highest
      Delivery Order ticked in it, and lines with nothing ticked are left out.
    </p>
    <div class="overflow-x-auto">
      <table class="w-full text-left text-sm" :aria-labelledby="headingId">
        <thead class="text-muted">
          <tr class="border-b border-default">
            <th scope="col" class="py-2 pr-4 font-medium">Compare</th>
            <th scope="col" class="py-2 pr-4 font-medium">Review</th>
            <th scope="col" class="py-2 pr-4 font-medium">Delivery Order</th>
            <th scope="col" class="py-2 pr-4 font-medium">Phase</th>
            <th
              v-for="{ key, label } in progressMeasures"
              :key="key"
              scope="col"
              class="py-2 pr-4 font-medium"
            >
              {{ label }}
            </th>
            <th scope="col" class="py-2 pr-4 font-medium">Business Readiness</th>
            <th scope="col" class="py-2 pr-4 font-medium">QA recommendation</th>
            <th scope="col" class="py-2 font-medium">Decision</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="review in reviews" :key="review.id" class="border-b border-default align-top">
            <td class="py-2 pr-4">
              <UCheckbox
                :aria-label="`Compare ${review.name}`"
                :model-value="selectedIds.includes(review.id)"
                :disabled="review.status !== 'confirmed'"
                @update:model-value="(isChecked) => emit('select', review.id, isChecked === true)"
              />
            </td>
            <th scope="row" class="py-2 pr-4 font-normal">
              <ULink
                :to="reviewLink(projectId, review.id)"
                class="font-medium wrap-anywhere text-highlighted hover:underline"
              >
                {{ review.name }}
              </ULink>
              <p v-if="review.releaseVersion" class="text-muted">{{ review.releaseVersion }}</p>
              <AcceptanceReviewStatus
                :status="review.status"
                :completed-at="review.completedAt ?? undefined"
              />
            </th>
            <td class="py-2 pr-4">{{ deliveryText(review) }}</td>
            <td class="py-2 pr-4">{{ review.phase }}</td>
            <td v-for="{ key } in progressMeasures" :key="key" class="py-2 pr-4">
              {{ measureText(review.measures[key], review.measures.total) }}
            </td>
            <td class="py-2 pr-4">
              <VerificationBadge :labels="readinessStatuses" :value="review.readiness.status" />
            </td>
            <td class="py-2 pr-4">
              <template v-if="review.recommendation">
                <VerificationBadge
                  :labels="readinessStatuses"
                  :value="review.recommendation.status"
                />
                <p v-if="review.recommendation.outdated" class="text-muted">Outdated</p>
              </template>
              <span v-else class="text-muted">None</span>
            </td>
            <td class="py-2">
              <VerificationBadge
                v-if="review.decisionStatus"
                :labels="overallStatuses"
                :value="review.decisionStatus"
              />
              <span v-else class="text-muted">Not recorded</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
