<script setup lang="ts">
/** Explains how to write the first Scenario. */
const { can } = useProjectPermissions()
const { linkTo } = useQaAssets()

const example = `# Checkout

Implemented by \`tests/browser/checkout.spec.ts\`.

## Cases

### A customer pays by card (positive)

1. Open the cart.
2. Pay with a valid card.

### An expired card is refused (negative)
`
</script>

<template>
  <section
    aria-labelledby="scenario-how-to"
    class="space-y-3 rounded-md border border-default p-4 text-sm sm:p-6"
  >
    <h2 id="scenario-how-to" class="text-base font-medium text-highlighted">No Scenarios yet</h2>
    <p class="max-w-prose">
      A Scenario says in plain words what to test. It is a Markdown file in
      <code>scenarios/</code>. Its first heading is the title, and the heading of each case ends
      with (positive), (negative), (edge) or (security). Name the Test Specs that implement it by
      their path:
    </p>
    <pre
      tabindex="0"
      aria-label="Example of a Scenario"
      class="overflow-x-auto rounded-md bg-elevated/50 p-3 font-mono text-xs"
    ><code>{{ example }}</code></pre>
    <UButton
      v-if="can('qa_assets:update')"
      label="Write a Scenario"
      icon="i-lucide-plus"
      :to="linkTo({ view: 'new', path: 'scenarios' })"
    />
  </section>
</template>
