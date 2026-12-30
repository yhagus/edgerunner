<script setup lang="ts">
/** The three measures of each group of the agreed requirements. */
defineProps<{
  caption: string
  groupLabel: string
  rows: { key: string; name: string; measures: ProgressMeasures }[]
}>()
</script>

<template>
  <div class="overflow-x-auto">
    <table class="w-full text-left text-sm">
      <caption class="pb-2 text-left font-medium text-highlighted">
        {{ caption }}
      </caption>
      <thead class="text-muted">
        <tr class="border-b border-default">
          <th scope="col" class="py-2 pr-4 font-medium">{{ groupLabel }}</th>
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
        <tr v-for="row in rows" :key="row.key" class="border-b border-default">
          <th scope="row" class="py-2 pr-4 font-normal wrap-anywhere">
            {{ row.name }}
          </th>
          <td v-for="{ key } in progressMeasures" :key="key" class="py-2 pr-4">
            {{ measureText(row.measures[key], row.measures.total) }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
