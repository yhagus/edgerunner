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
const theme = ref<'system' | 'light' | 'dark'>('system')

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
  <main class="shared-page" :data-theme="theme">
    <div class="shared-content">
      <div class="theme-controls" aria-label="Report theme">
        <button type="button" :aria-pressed="theme === 'system'" @click="theme = 'system'">
          System theme
        </button>
        <button type="button" :aria-pressed="theme === 'light'" @click="theme = 'light'">
          Light theme
        </button>
        <button type="button" :aria-pressed="theme === 'dark'" @click="theme = 'dark'">
          Dark theme
        </button>
      </div>
      <p v-if="loading">Loading report…</p>
      <template v-else-if="report">
        <TestRunRecipientReport
          :branding="report.branding"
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
        <QaFindingRecipientReport
          :branding="finding.branding"
          :report="finding"
          :related-run="finding.relatedRun"
        />
        <p class="mt-6 text-sm">Published {{ new Date(finding.publishedAt).toLocaleString() }}</p>
      </template>
      <section v-else>
        <h1 class="text-xl font-semibold">This report is unavailable</h1>
        <p class="mt-3">Please contact the sender for an updated link.</p>
      </section>
    </div>
  </main>
</template>

<style scoped>
.shared-page {
  min-height: 100vh;
  background: white;
  color: #111827;
  padding: 1.5rem;
}
.shared-content {
  max-width: 48rem;
  margin: 0 auto;
  overflow-wrap: anywhere;
}
.theme-controls {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  margin-bottom: 1.5rem;
}
.theme-controls button {
  border: 1px solid currentColor;
  border-radius: 0.375rem;
  padding: 0.4rem 0.65rem;
}
.theme-controls button[aria-pressed='true'] {
  font-weight: 700;
  text-decoration: underline;
}
.shared-page[data-theme='dark'] {
  background: #111827;
  color: #f9fafb;
  color-scheme: dark;
}
@media (prefers-color-scheme: dark) {
  .shared-page[data-theme='system'] {
    background: #111827;
    color: #f9fafb;
    color-scheme: dark;
  }
}
@media print {
  .shared-page,
  .shared-page[data-theme] {
    background: white;
    color: black;
    color-scheme: light;
    padding: 0;
  }
  .theme-controls {
    display: none;
  }
}
</style>
