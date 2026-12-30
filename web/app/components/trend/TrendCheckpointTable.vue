<script setup lang="ts">
/** Each Planned Checkpoint of the plan as it was then, beside what was reached. */
defineProps<{ checkpoints: CheckpointResult[]; plan: DeliveryPlan | null }>()

const headingId = useId()
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <h3 :id="headingId" class="font-semibold text-highlighted">Planned and actual</h3>
    <p v-if="checkpoints.length === 0 || !plan" class="text-sm text-muted">
      No Planned Checkpoints had been recorded by the end of this period.
    </p>
    <template v-else>
      <p class="text-sm text-muted">
        Compared with version {{ plan.version }} of the plan. Actual is at the end of the date, or
        at the end of the period when that is earlier.
      </p>
      <div class="overflow-x-auto">
        <table class="w-full text-left text-sm" :aria-labelledby="headingId">
          <thead class="text-muted">
            <tr class="border-b border-default">
              <th scope="col" class="py-2 pr-4 font-medium">Date</th>
              <th
                v-for="{ key, label } in progressMeasures"
                :key="key"
                scope="col"
                class="py-2 pr-4 font-medium"
              >
                {{ label }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="{ planned, actual } in checkpoints"
              :key="planned.date"
              class="border-b border-default align-top"
            >
              <th scope="row" class="py-2 pr-4 font-normal">{{ planned.date }}</th>
              <td v-for="{ key } in progressMeasures" :key="key" class="py-2 pr-4">
                <p>Planned {{ planned[key] }}%</p>
                <p class="text-muted">
                  {{
                    actual ? `Actual ${measureText(actual[key], actual.total)}` : 'Date not reached'
                  }}
                </p>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </section>
</template>
