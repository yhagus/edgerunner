<script setup lang="ts">
/** The three measures of each group of the agreed requirements. */
const props = defineProps<{
  language?: string
  caption: string
  groupLabel: string
  rows: { key: string; name: string; measures: ProgressMeasures }[]
}>()

const words = computed(() => reportWords(props.language ?? 'en'))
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
            v-for="{ key } in progressMeasures"
            :key="key"
            scope="col"
            class="py-2 pr-4 font-medium"
          >
            {{ words.measures[key] }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.key" class="border-b border-default">
          <th scope="row" class="min-w-24 py-2 pr-4 font-normal wrap-break-word">
            {{ row.name }}
          </th>
          <td v-for="{ key } in progressMeasures" :key="key" class="py-2 pr-4">
            {{ words.measureText(row.measures[key], row.measures.total) }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
