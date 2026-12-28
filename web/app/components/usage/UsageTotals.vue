<script setup lang="ts">
/** The sums over all groups of a usage report. */
const props = defineProps<{ totals: UsageTotals }>()

const tokenKinds = computed(() => {
  const { cacheCreationTokens, cacheReadTokens, inputTokens, outputTokens } = props.totals
  return [
    `${numberText(inputTokens)} input · ${numberText(outputTokens)} output`,
    `${numberText(cacheCreationTokens)} cache writes · ${numberText(cacheReadTokens)} cache reads`,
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
      notes: cost ? ['Estimated cost'] : [],
      gap: unknownCostTurns > 0 && `${turnsText(unknownCostTurns)} with unknown cost not included`,
    },
    {
      term: 'Duration',
      value: durationText(durationMs),
      notes: [`${durationText(modelDurationMs)} waiting for the model`],
    },
    {
      term: 'Turns',
      value: numberText(turns),
      notes: [`${numberText(modelCalls)} model calls`],
    },
  ]
})
</script>

<template>
  <dl
    aria-label="Totals"
    class="grid shrink-0 gap-px overflow-hidden rounded-md border border-default bg-default text-xs text-muted tabular-nums sm:grid-cols-2 xl:grid-cols-[1.5fr_1.3fr_1fr_0.8fr]"
  >
    <div
      v-for="{ term, value, notes, gap } in figures"
      :key="term"
      class="flex min-w-0 flex-wrap content-start items-baseline gap-x-2 px-3 py-2 ring-1 ring-default"
    >
      <dt class="text-sm">{{ term }}</dt>
      <dd class="text-lg font-semibold wrap-anywhere text-highlighted">{{ value }}</dd>
      <dd v-for="note in notes" :key="note" class="w-full">{{ note }}</dd>
      <dd v-if="gap" class="flex w-full items-center gap-1 text-default">
        <UIcon name="i-lucide-circle-help" class="shrink-0 text-warning" /> {{ gap }}
      </dd>
    </div>
  </dl>
</template>
