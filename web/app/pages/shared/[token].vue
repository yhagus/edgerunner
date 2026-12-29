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

const password = ref('')
const passwordRequired = ref(false)
const attempted = ref(false)

async function loadReport() {
  loading.value = true
  try {
    const options: RequestInit = {
      credentials: 'omit',
      referrerPolicy: 'no-referrer',
      cache: 'no-store',
      headers: password.value
        ? {
            'X-Share-Password': btoa(
              String.fromCharCode(...new TextEncoder().encode(password.value)),
            ),
          }
        : {},
    }
    const token = encodeURIComponent(String(route.params.token))
    const response = await fetch(
      `${config.public.apiBaseUrl}/api/v1/shared-reports/${token}`,
      options,
    )
    if (response.ok) {
      report.value = await response.json()
      passwordRequired.value = false
      return
    }
    const findingResponse = await fetch(
      `${config.public.apiBaseUrl}/api/v1/shared-findings/${token}`,
      options,
    )
    if (findingResponse.ok) {
      finding.value = await findingResponse.json()
      passwordRequired.value = false
      return
    }
    passwordRequired.value = response.status === 401 || findingResponse.status === 401
  } catch {
    passwordRequired.value = false
  } finally {
    loading.value = false
  }
}
function submitPassword() {
  attempted.value = true
  void loadReport()
}
onMounted(loadReport)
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
      <form v-else-if="passwordRequired" @submit.prevent="submitPassword">
        <h1 class="text-xl font-semibold">Password required</h1>
        <p class="mt-3">Enter the password provided by the sender.</p>
        <label class="mt-3 block"
          >Password
          <input
            v-model="password"
            type="password"
            autocomplete="current-password"
            maxlength="128"
            required
        /></label>
        <p v-if="attempted" role="alert">
          Unable to open the report. Check the password and try again.
        </p>
        <button type="submit">Open report</button>
      </form>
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
