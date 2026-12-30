<script setup lang="ts">
/** The values behind the charts, oldest first. */
defineProps<{ points: TrendPoint[] }>()

const headingId = useId()
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <h3 :id="headingId" class="font-semibold text-highlighted">Dated figures</h3>
    <div class="overflow-x-auto">
      <table class="w-full text-left text-sm" :aria-labelledby="headingId">
        <thead class="text-muted">
          <tr class="border-b border-default">
            <th scope="col" class="py-2 pr-4 font-medium">As of</th>
            <th scope="col" class="py-2 pr-4 font-medium">Requirements agreed</th>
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
          <tr v-for="point in points" :key="point.at" class="border-b border-default align-top">
            <th scope="row" class="py-2 pr-4 font-normal">
              <NuxtTime :datetime="point.at" date-style="medium" time-style="medium" />
            </th>
            <td class="py-2 pr-4">{{ point.measures.total }}</td>
            <td v-for="{ key } in progressMeasures" :key="key" class="py-2 pr-4">
              {{ measureText(point.measures[key], point.measures.total) }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
