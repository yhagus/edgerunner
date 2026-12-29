<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
defineProps<{
  branding?: import('~/api/api-client').Schemas['ReportBranding']
  report: Pick<
    Schemas['SharedFindingReport'],
    | 'title'
    | 'severity'
    | 'status'
    | 'description'
    | 'steps'
    | 'environment'
    | 'expected'
    | 'actual'
  >
  relatedRun?: Schemas['SharedFindingRunSummary'] | null
}>()
</script>
<template>
  <article class="space-y-5">
    <ReportBrandingHeader :branding="branding" />
    <h1 class="text-2xl font-semibold">{{ report.title }}</h1>
    <p>Severity: {{ report.severity }} · Status: {{ report.status }}</p>
    <p v-if="report.environment">Target Environment: {{ report.environment }}</p>
    <section v-if="report.description">
      <h2 class="font-semibold">Description</h2>
      <p class="whitespace-pre-wrap">{{ report.description }}</p>
    </section>
    <section v-if="report.steps?.length">
      <h2 class="font-semibold">Steps to reproduce</h2>
      <ol class="list-decimal ps-6">
        <li v-for="(item, i) in report.steps" :key="i" class="whitespace-pre-wrap">{{ item }}</li>
      </ol>
    </section>
    <section v-if="report.expected">
      <h2 class="font-semibold">Expected behavior</h2>
      <p class="whitespace-pre-wrap">{{ report.expected }}</p>
    </section>
    <section v-if="report.actual">
      <h2 class="font-semibold">Actual behavior</h2>
      <p class="whitespace-pre-wrap">{{ report.actual }}</p>
    </section>
    <section v-if="relatedRun">
      <h2 class="font-semibold">Related Test Run</h2>
      <p>Status: {{ relatedRun.status }}</p>
      <p>
        Passed: {{ relatedRun.counts.passed }} · Failed: {{ relatedRun.counts.failed }} · Flaky:
        {{ relatedRun.counts.flaky }} · Skipped: {{ relatedRun.counts.skipped }}
      </p>
      <p>Duration: {{ relatedRun.durationMs }} ms</p>
    </section>
    <ReportBrandingFooter :branding="branding" />
  </article>
</template>
