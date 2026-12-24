<script setup lang="ts">
/** The code behind a QA Finding. */
defineProps<{ references: QaFindingCodeReference[] }>()

const headingId = useId()
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <h3 :id="headingId" class="text-sm font-medium text-highlighted">Code</h3>
    <ul role="list" :aria-labelledby="headingId" class="space-y-4">
      <QaFindingCodeItem
        v-for="(reference, index) in references"
        :key="index"
        :reference="reference"
      />
    </ul>
  </section>
</template>
