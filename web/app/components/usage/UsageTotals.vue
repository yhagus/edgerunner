<script setup lang="ts">
/** The sums over all groups of a usage report. */
const props = defineProps<{ totals: UsageTotals }>()

const tokenKinds = computed(() => {
  const { cacheCreationTokens, cacheReadTokens, inputTokens, outputTokens } = props.totals
  return [
    `${numberText(inputTokens)} input`,
    `${numberText(outputTokens)} output`,
    `${numberText(cacheCreationTokens)} written to the cache`,
    `${numberText(cacheReadTokens)} read from the cache`,
  ]
})

const figures = computed(() => {
  const { cost, durationMs, modelCalls, modelDurationMs, totalTokens, turns } = props.totals
  const { unknownCostTurns, unreportedTurns } = props.totals
  const areTokensUnknown = hasUnknownTokens(props.totals)
  return [
    {
      term: 'Tokens',
      value: areTokensUnknown ? 'Unknown' : numberText(totalTokens),
      notes: areTokensUnknown ? [] : tokenKinds.value,
      gap: unreportedTurns > 0 && `${turnsText(unreportedTurns)} without reported tokens`,
    },
    {
      term: 'Cost',
      value: costText(cost),
      notes: cost ? ['An estimate, not a bill'] : [],
      gap: unknownCostTurns > 0 && `${turnsText(unknownCostTurns)} with unknown cost not included`,
    },
    {
      term: 'Duration',
      value: durationText(durationMs),
      notes: [`${durationText(modelDurationMs)} of it waiting for the model`],
    },
    {
      term: 'Turns',
      value: numberText(turns),
      notes: [`${numberText(modelCalls)} calls to the model`],
    },
  ]
})
</script>

<template>
  <dl
    aria-label="Totals"
    class="grid shrink-0 gap-px overflow-hidden rounded-md border border-default bg-accented sm:grid-cols-2 xl:grid-cols-4"
  >
    <div v-for="{ term, value, notes, gap } in figures" :key="term" class="bg-default p-4">
      <dt class="text-xs text-muted">{{ term }}</dt>
      <dd class="mt-1 text-xl font-semibold text-highlighted">{{ value }}</dd>
      <dd v-for="note in notes" :key="note" class="text-xs text-muted">{{ note }}</dd>
      <dd v-if="gap" class="mt-1 flex items-center gap-1 text-xs">
        <UIcon name="i-lucide-circle-help" class="shrink-0 text-warning" /> {{ gap }}
      </dd>
    </div>
  </dl>
</template>
