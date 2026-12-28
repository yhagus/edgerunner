<script setup lang="ts">
import type { Schemas } from '~/api/api-client'

definePageMeta({ layout: false, public: true })
useHead({
  title: 'Shared report',
  meta: [
    { name: 'robots', content: 'noindex, nofollow, noarchive' },
    { name: 'referrer', content: 'no-referrer' },
  ],
})

const route = useRoute()
const config = useRuntimeConfig()
const report = ref<Schemas['SharedTestRunReport']>()
const finding = ref<Schemas['SharedFindingReport']>()
const loading = ref(true)

onMounted(async () => {
  try {
    const response = await fetch(
      `${config.public.apiBaseUrl}/api/v1/shared-reports/${encodeURIComponent(String(route.params.token))}`,
      { credentials: 'omit', referrerPolicy: 'no-referrer', cache: 'no-store' },
    )
    if (response.ok) report.value = (await response.json()) as Schemas['SharedTestRunReport']
    else {
      const findingResponse = await fetch(
        `${config.public.apiBaseUrl}/api/v1/shared-findings/${encodeURIComponent(String(route.params.token))}`,
        { credentials: 'omit', referrerPolicy: 'no-referrer', cache: 'no-store' },
      )
      if (findingResponse.ok)
        finding.value = (await findingResponse.json()) as Schemas['SharedFindingReport']
    }
  } catch {
    // The same unavailable message covers network failures and inactive links.
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <main class="mx-auto max-w-3xl p-6 sm:p-10">
    <p v-if="loading">Loading report…</p>
    <template v-else-if="report">
      <TestRunRecipientReport
        :report="report"
        :draft="report"
        :results="report.results"
        :show-results="report.showResults"
        :results-filtered="report.resultsFiltered"
        :qa-notes="report.qaNotes"
        :hide-summary="report.hideSummary"
        :hide-duration="report.hideDuration"
        :hide-qa-notes="report.hideQaNotes"
      />
      <p class="mt-6 text-sm">Published {{ new Date(report.publishedAt).toLocaleString() }}</p>
    </template>
    <template v-else-if="finding">
      <QaFindingRecipientReport :report="finding" :related-run="finding.relatedRun" />
      <p class="mt-6 text-sm">Published {{ new Date(finding.publishedAt).toLocaleString() }}</p>
    </template>
    <section v-else>
      <h1 class="text-xl font-semibold">This report is unavailable</h1>
      <p class="mt-3">Please contact the sender for an updated link.</p>
    </section>
  </main>
</template>
