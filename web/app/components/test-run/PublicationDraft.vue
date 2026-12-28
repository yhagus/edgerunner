<script setup lang="ts">
import { unwrap } from '~/api/api-client'

const props = defineProps<{ projectId: string; sourceId: string }>()
const api = useApi()
const open = ref(false)
const step = ref('Content')
const draft = reactive({
  internalName: '',
  title: '',
  summary: '',
  limitations: '',
  recommendation: '',
})
const loaded = ref(false)
const saving = ref(false)
const error = ref('')
const report = ref<import('~/api/api-client').Schemas['TestRunReportPreview']>()
const path = { projectId: props.projectId, id: props.sourceId }
let timer: ReturnType<typeof setTimeout> | undefined
let pending = Promise.resolve()

async function load() {
  loaded.value = false
  error.value = ''
  try {
    await pending
    const [saved, preview] = await Promise.all([
      unwrap(
        api.GET('/api/v1/projects/{projectId}/test-runs/{id}/publication-draft', {
          params: { path },
        }),
      ),
      unwrap(
        api.GET('/api/v1/projects/{projectId}/test-runs/{id}/report-preview', { params: { path } }),
      ),
    ])
    Object.assign(draft, saved)
    report.value = preview
    loaded.value = true
  } catch {
    error.value = 'The draft could not be loaded. Check your access and try again.'
  }
}
function save() {
  const body = { ...draft }
  saving.value = true
  pending = pending
    .catch(() => {})
    .then(async () => {
      try {
        await unwrap(
          api.PUT('/api/v1/projects/{projectId}/test-runs/{id}/publication-draft', {
            params: { path },
            body,
          }),
        )
        error.value = ''
      } catch {
        error.value = 'The draft could not be saved. Check your access and try again.'
      } finally {
        saving.value = false
      }
    })
}
watch(
  draft,
  () => {
    if (!loaded.value) return
    clearTimeout(timer)
    timer = setTimeout(() => {
      timer = undefined
      save()
    }, 400)
  },
  { deep: true },
)
watch(open, (value) => {
  if (value) void load()
  else if (timer) {
    clearTimeout(timer)
    timer = undefined
    if (loaded.value) save()
  }
})
</script>

<template>
  <UModal v-model:open="open" title="Share Test Run" description="Private publication draft">
    <UButton label="Share" icon="i-lucide-share-2" />
    <template #body>
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-if="!loaded && !error">Loading draft…</p>
      <div v-if="loaded" class="space-y-4">
        <nav aria-label="Draft steps" class="flex flex-wrap gap-2">
          <UButton
            v-for="name in ['Content', 'Evidence', 'Access', 'Preview']"
            :key="name"
            :label="name"
            :variant="step === name ? 'solid' : 'outline'"
            @click="step = name"
          />
        </nav>
        <p class="text-sm text-muted">{{ saving ? 'Saving…' : 'Changes save automatically.' }}</p>
        <div v-if="step === 'Content'" class="space-y-3">
          <label class="block"
            >Title <input v-model="draft.title" class="w-full rounded border border-default p-2"
          /></label>
          <label class="block"
            >Summary
            <textarea v-model="draft.summary" class="w-full rounded border border-default p-2" />
          </label>
          <label class="block"
            >Known limitations
            <textarea
              v-model="draft.limitations"
              class="w-full rounded border border-default p-2"
            />
          </label>
          <label class="block"
            >Recommendation
            <textarea
              v-model="draft.recommendation"
              class="w-full rounded border border-default p-2"
            />
          </label>
        </div>
        <p v-else-if="step === 'Evidence'">
          No evidence selected. Evidence selection is not available yet.
        </p>
        <div v-else-if="step === 'Access'" class="space-y-3">
          <label class="block"
            >Internal name
            <input v-model="draft.internalName" class="w-full rounded border border-default p-2"
          /></label>
          <p>Link access settings are not available yet. This draft has no recipient URL.</p>
        </div>
        <article v-else-if="report" class="space-y-3">
          <h2 class="text-xl font-semibold">{{ draft.title || 'Test Run Report' }}</h2>
          <p class="whitespace-pre-wrap">{{ draft.summary }}</p>
          <p>Recorded outcome: {{ report.status }}</p>
          <p>Pass Rate: {{ reportPassRate(report.counts) }}</p>
          <p>
            {{ report.counts.total }} total · {{ report.counts.passed }} passed ·
            {{ report.counts.failed }} failed · {{ report.counts.flaky }} flaky ·
            {{ report.counts.skipped }} skipped
          </p>
          <p v-if="report.failureMessage">{{ report.failureMessage }}</p>
          <p v-if="report.resultsTruncated">
            Individual test details were truncated. Counts cover the full Test Run.
          </p>
          <section v-if="draft.limitations">
            <h3>Known limitations</h3>
            <p class="whitespace-pre-wrap">{{ draft.limitations }}</p>
          </section>
          <section v-if="draft.recommendation">
            <h3>Recommendation</h3>
            <p class="whitespace-pre-wrap">{{ draft.recommendation }}</p>
          </section>
          <p>Review this preview again after making changes. Publishing is not available yet.</p>
        </article>
      </div>
    </template>
  </UModal>
</template>
