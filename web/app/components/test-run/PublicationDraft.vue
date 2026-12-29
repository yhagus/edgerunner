<script setup lang="ts">
import { unwrap } from '~/api/api-client'

const props = defineProps<{
  renew?: boolean
  replaceId?: string
  projectId: string
  sourceId: string
}>()
const emit = defineEmits<{ published: [] }>()
const api = useApi()
const { evidence, previews, recordings, restoreEvidence, policyNotice } = usePublicationEvidence()
const project = useProject()
const refreshProject = useProjectRefresh()
const previewBranding = ref({ ...project.value.reportBranding })
async function selectStep(name: string) {
  if (name === 'Preview') {
    await refreshProject()
    previewBranding.value = { ...project.value.reportBranding }
  }
  step.value = name
}
const open = ref(false)
const step = ref('Content')
const draft = reactive({
  internalName: '',
  title: '',
  summary: '',
  limitations: '',
  recommendation: '',
  qaNotes: '',
  hiddenSections: [] as string[],
  template: 'executive',
  showResults: false,
  showFailures: false,
  results: [] as { id: string; title: string; failure: string }[],
})
const loaded = ref(false)
const saving = ref(false)
const reviewed = ref(false)
const revision = ref('')
const textIssues = ref<{ section: string; blocked: boolean }[]>([])
const acknowledgePersonalInformation = ref(false)
const error = ref('')
const password = ref('')
const newPassword = ref('')
const expiryDays = ref(project.value.sharingSettings.defaultExpiryDays)
const expiryChoices = computed(() => {
  const choices = [1, 7, 30, 90].filter(
    (days) => days <= project.value.sharingSettings.maxExpiryDays,
  )
  if (project.value.access.relationship === 'owner' && project.value.sharingSettings.allowPermanent)
    choices.push(0)
  return choices
})
const publishedURL = ref('')
const publishedID = ref('')
const expiresAt = ref('')
const managing = ref(false)
const publishing = ref(false)
const report = ref<import('~/api/api-client').Schemas['TestRunReportPreview']>()
const sourceResults = ref<import('~/api/api-client').Schemas['TestRunResultView'][]>([])
const resultFilter = ref('')
const visibleResults = computed(() =>
  sourceResults.value.filter((r) => !resultFilter.value || r.status === resultFilter.value),
)
const previewResults = computed(() =>
  draft.results.map((r) => ({
    title: r.title,
    status: sourceResults.value.find((s) => s.id === r.id)?.status ?? 'unavailable',
    failure:
      draft.showFailures &&
      ['failed', 'flaky'].includes(sourceResults.value.find((s) => s.id === r.id)?.status ?? '')
        ? r.failure
        : '',
  })),
)
function chooseTemplate(name: string) {
  draft.template = name
  if (name === 'custom') return
  if ((name === 'developer' || name === 'client') && !draft.results.length)
    draft.results = sourceResults.value.map((r) => ({ id: r.id, title: r.title, failure: '' }))
  draft.showResults = name === 'developer' || name === 'client'
  draft.showFailures = name === 'developer'
}
function toggleResult(
  result: import('~/api/api-client').Schemas['TestRunResultView'],
  checked: boolean,
) {
  if (checked && !draft.results.some((item) => item.id === result.id))
    draft.results.push({ id: result.id, title: result.title, failure: '' })
  if (!checked) draft.results = draft.results.filter((item) => item.id !== result.id)
}

const path = { projectId: props.projectId, id: props.sourceId }
let timer: ReturnType<typeof setTimeout> | undefined
let pending = Promise.resolve()
let editVersion = 0

async function load() {
  loaded.value = false
  error.value = ''
  try {
    await pending
    const [saved, preview] = await Promise.all([
      unwrap(
        api.GET('/api/v1/projects/{projectId}/test-runs/{id}/publication-draft', {
          params: { path, query: { replaceId: props.replaceId } },
        }),
      ),
      unwrap(
        api.GET('/api/v1/projects/{projectId}/test-runs/{id}/report-preview', { params: { path } }),
      ),
    ])
    restoreEvidence(saved.evidence)
    Object.assign(draft, {
      internalName: saved.internalName,
      title: saved.title,
      summary: saved.summary,
      limitations: saved.limitations,
      recommendation: saved.recommendation,
      qaNotes: saved.qaNotes,
      hiddenSections: saved.hiddenSections ?? [],
      template: saved.template || 'executive',
      showResults: saved.showResults,
      showFailures: saved.showFailures,
      results: saved.results ?? [],
    })
    sourceResults.value = []
    let page = 1
    while (true) {
      const response = await unwrap(
        api.GET('/api/v1/projects/{projectId}/test-runs/{id}/results', {
          params: { path, query: { page, limit: 100 } },
        }),
      )
      sourceResults.value.push(...(response.items ?? []))
      if (sourceResults.value.length >= response.total || !response.items?.length) break
      page++
    }
    revision.value = saved.revision
    reviewed.value = saved.reviewed && !props.replaceId && !saved.evidence
    textIssues.value = saved.textIssues ?? []
    acknowledgePersonalInformation.value = false
    report.value = preview
    await nextTick()
    loaded.value = true
  } catch {
    error.value = 'The draft could not be loaded. Check your access and try again.'
  }
}
function save() {
  const body = JSON.parse(
    JSON.stringify({ ...draft, evidence: evidence.value }),
  ) as typeof draft & { evidence: typeof evidence.value }
  saving.value = true
  pending = pending
    .catch(() => {})
    .then(async () => {
      try {
        const saved = await unwrap(
          api.PUT('/api/v1/projects/{projectId}/test-runs/{id}/publication-draft', {
            params: { path },
            body: { ...body, replaceId: props.replaceId },
          }),
        )
        revision.value = saved.revision
        textIssues.value = saved.textIssues ?? []
        reviewed.value =
          JSON.stringify(body) === JSON.stringify({ ...draft, evidence: evidence.value }) &&
          saved.reviewed &&
          !evidence.value.images.length &&
          !evidence.value.videos.length
        error.value = ''
      } catch {
        error.value = 'The draft could not be saved. Check your access and try again.'
      } finally {
        saving.value = false
      }
    })
}
watch(
  [draft, evidence],
  () => {
    if (!loaded.value) return
    reviewed.value = false
    publishedURL.value = ''
    acknowledgePersonalInformation.value = false
    editVersion++
    clearTimeout(timer)
    timer = setTimeout(() => {
      timer = undefined
      save()
    }, 400)
  },
  { deep: true },
)
async function confirmReview() {
  if (timer) {
    clearTimeout(timer)
    timer = undefined
    save()
  }
  if (!revision.value && !saving.value) save()
  await pending
  if (error.value || !revision.value) return
  const reviewing = revision.value
  const version = editVersion
  try {
    const result = await unwrap(
      api.POST('/api/v1/projects/{projectId}/test-runs/{id}/publication-draft/review', {
        params: { path },
        body: {
          revision: reviewing,
          branding: previewBranding.value,
          evidence: evidence.value,
          replaceId: props.replaceId,
          acknowledgePersonalInformation: acknowledgePersonalInformation.value,
        },
      }),
    )
    if (editVersion === version && revision.value === reviewing && result.revision === reviewing) {
      reviewed.value = result.reviewed
      textIssues.value = result.textIssues ?? []
    }
  } catch {
    reviewed.value = false
    error.value = 'The draft changed or could not be reviewed. Save and review it again.'
  }
}
async function copyLink() {
  await navigator.clipboard.writeText(publishedURL.value)
}
async function publish() {
  if (!reviewed.value || saving.value) return
  publishing.value = true
  try {
    const result = await unwrap(
      api.POST('/api/v1/projects/{projectId}/test-runs/{id}/publication-draft/publish', {
        params: { path },
        body: {
          evidence: evidence.value,
          replaceId: props.replaceId,
          revision: revision.value,
          renew: props.renew,
          expiryDays: expiryDays.value,
          password: password.value,
        },
      }),
    )
    if (!props.replaceId) {
      loaded.value = false
      restoreEvidence()
      reviewed.value = false
      password.value = ''
      await nextTick()
      loaded.value = true
    }
    publishedURL.value = result.url
    publishedID.value = result.id
    if (props.replaceId) {
      reviewed.value = false
      emit('published')
      await load()
    }
    expiresAt.value = result.expiresAt ?? ''
    error.value = ''
  } catch {
    error.value =
      'The report could not be published. Check the expiry and your access, then review again.'
  } finally {
    publishing.value = false
  }
}
async function changeExpiry(changePassword = false, removePassword = false) {
  try {
    const result = await unwrap(
      api.PATCH('/api/v1/projects/{projectId}/shared-reports/{id}', {
        params: { path: { projectId: props.projectId, id: publishedID.value } },
        body: changePassword
          ? { password: removePassword ? '' : newPassword.value }
          : { expiryDays: expiryDays.value },
      }),
    )
    expiresAt.value = result.expiresAt ?? ''
    error.value = ''
  } catch {
    error.value = 'The expiry could not be changed. Check the Project settings and your access.'
  }
}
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
    <UButton
      :label="renew ? 'Review and renew' : replaceId ? 'Update report' : 'Share'"
      icon="i-lucide-share-2"
    />
    <template #body>
      <p v-if="policyNotice" role="status">{{ policyNotice }}</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-if="!loaded && !error">Loading draft…</p>
      <div v-if="loaded" class="space-y-4">
        <nav aria-label="Draft steps" class="flex flex-wrap gap-2">
          <UButton
            v-for="name in ['Content', 'Evidence', 'Access', 'Preview']"
            :key="name"
            :label="name"
            :variant="step === name ? 'solid' : 'outline'"
            @click="selectStep(name)"
          />
        </nav>
        <p class="text-sm text-muted">{{ saving ? 'Saving…' : 'Changes save automatically.' }}</p>
        <div v-if="step === 'Content'" class="space-y-3">
          <label class="block"
            >Template
            <select
              :value="draft.template"
              @change="chooseTemplate(($event.target as HTMLSelectElement).value)"
            >
              <option value="executive">Executive</option>
              <option value="developer">Developer</option>
              <option value="client">Client</option>
              <option value="custom">Custom</option>
            </select></label
          >
          <label class="block"
            ><input v-model="draft.showResults" type="checkbox" /> Include individual results</label
          >
          <label v-if="draft.showResults" class="block"
            ><input v-model="draft.showFailures" type="checkbox" /> Include reviewed failure
            descriptions</label
          >
          <div v-if="draft.showResults" class="space-y-2">
            <label
              >Filter results
              <select v-model="resultFilter">
                <option value="">All</option>
                <option
                  v-for="status in ['passed', 'failed', 'flaky', 'skipped', 'interrupted']"
                  :key="status"
                  :value="status"
                >
                  {{ status }}
                </option>
              </select></label
            >
            <div v-for="result in visibleResults" :key="result.id">
              <label
                ><input
                  type="checkbox"
                  :checked="draft.results.some((item) => item.id === result.id)"
                  @change="toggleResult(result, ($event.target as HTMLInputElement).checked)"
                />
                {{ result.title }} ({{ result.status }})</label
              >
            </div>
            <div v-for="result in draft.results" :key="result.id">
              <label class="block"
                >Reviewed title
                <input
                  v-model="result.title"
                  class="w-full rounded border border-default p-2" /></label
              ><label v-if="draft.showFailures" class="block"
                >Reviewed failure description
                <textarea
                  v-model="result.failure"
                  class="w-full rounded border border-default p-2"
                />
              </label>
            </div>
          </div>
          <label class="block"
            >Title <input v-model="draft.title" class="w-full rounded border border-default p-2"
          /></label>
          <label class="block"
            >Summary
            <textarea v-model="draft.summary" class="w-full rounded border border-default p-2" />
          </label>
          <label class="block"
            >QA notes
            <textarea v-model="draft.qaNotes" class="w-full rounded border border-default p-2" />
          </label>
          <label class="block"
            ><input v-model="draft.hiddenSections" type="checkbox" value="summary" /> Hide
            summary</label
          >
          <label class="block"
            ><input v-model="draft.hiddenSections" type="checkbox" value="duration" /> Hide
            duration</label
          >
          <label class="block"
            ><input v-model="draft.hiddenSections" type="checkbox" value="qa_notes" /> Hide QA
            notes</label
          >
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
        <PublicationEvidence
          v-else-if="step === 'Evidence'"
          v-model="evidence"
          v-model:previews="previews"
          v-model:recordings="recordings"
          :run-id="sourceId"
        />
        <div v-else-if="step === 'Access' && replaceId">
          The private name and password stay unchanged.
          <label v-if="project.sharingSettings.allowDownloads" class="block"
            ><input type="checkbox" v-model="evidence.pdf" /> Allow PDF download</label
          >
          <label v-if="renew"
            >Renew for
            <select v-model.number="expiryDays">
              <option v-for="days in expiryChoices" :key="days" :value="days">
                {{ days ? days + ' days' : 'No expiry' }}
              </option>
            </select>
          </label>
          <p v-else>The current expiry stays unchanged.</p>
        </div>
        <div v-else-if="step === 'Access'" class="space-y-3">
          <label v-if="project.sharingSettings.allowDownloads" class="block"
            ><input type="checkbox" v-model="evidence.pdf" /> Allow PDF download</label
          >
          <label class="block"
            >Password <span v-if="project.sharingSettings.requirePasswords">(required)</span>
            <input
              v-model="password"
              type="password"
              autocomplete="new-password"
              maxlength="128"
              class="w-full rounded border border-default p-2"
            />
          </label>
          <label class="block"
            >Internal name
            <input v-model="draft.internalName" class="w-full rounded border border-default p-2"
          /></label>
          <label class="block"
            >Expires
            <select v-model.number="expiryDays" class="w-full rounded border border-default p-2">
              <option v-for="days in expiryChoices" :key="days" :value="days">
                {{ days === 0 ? 'Never' : `${days} ${days === 1 ? 'day' : 'days'}` }}
              </option>
            </select>
          </label>
        </div>
        <div v-else-if="report" class="space-y-4">
          <TestRunRecipientReport
            :branding="previewBranding"
            :report="report"
            :draft="draft"
            :results="previewResults"
            :show-results="draft.showResults"
            :results-filtered="draft.results.length < sourceResults.length"
            :qa-notes="draft.qaNotes"
            :hide-summary="draft.hiddenSections.includes('summary')"
            :hide-duration="draft.hiddenSections.includes('duration')"
            :hide-qa-notes="draft.hiddenSections.includes('qa_notes')"
          /><img
            v-for="(src, id) in previews"
            :key="id"
            :src="src"
            alt="Reviewed screenshot"
            class="w-full"
          />
          <video v-for="(src, id) in recordings" :key="id" :src="src" controls class="w-full" />
          <p v-if="evidence.pdf">PDF download enabled</p>
          <p v-if="evidence.images.length + evidence.videos.length > 0 && !evidence.confirmed">
            Review the selection in Evidence. Confirm or remove unavailable items before publishing.
          </p>
          <p>
            {{
              reviewed
                ? 'This version has been reviewed.'
                : 'Review this version before publication.'
            }}
          </p>
          <ul v-if="textIssues.length" aria-label="Sensitive text checks">
            <li v-for="issue in textIssues" :key="issue.section">
              {{ issue.section }}:
              {{
                issue.blocked
                  ? 'Remove sensitive text before review.'
                  : 'Review possible personal information.'
              }}
            </li>
          </ul>
          <label v-if="textIssues.some((issue) => !issue.blocked)" class="block">
            <input v-model="acknowledgePersonalInformation" type="checkbox" />
            I reviewed the possible personal information in this version.
          </label>
          <UButton
            label="Confirm review"
            :disabled="
              saving ||
              reviewed ||
              (evidence.images.length + evidence.videos.length > 0 && !evidence.confirmed)
            "
            @click="confirmReview"
          />
          <UButton
            :label="renew ? 'Republish and renew' : replaceId ? 'Republish' : 'Publish'"
            :disabled="saving || !reviewed || publishing"
            @click="publish"
          />
          <div v-if="publishedURL" class="space-y-2">
            <p>Report published.</p>
            <UButton label="Copy link" @click="copyLink" />
            <a :href="publishedURL" target="_blank" rel="noopener noreferrer">Open report</a>
            <UButton label="Manage link" @click="managing = !managing" />
            <div v-if="managing">
              <p>Expires: {{ expiresAt ? new Date(expiresAt).toLocaleString() : 'Never' }}</p>
              <label
                >New expiry
                <select v-model.number="expiryDays" class="rounded border border-default p-2">
                  <option v-for="days in expiryChoices" :key="days" :value="days">
                    {{ days === 0 ? 'Never' : `${days} ${days === 1 ? 'day' : 'days'}` }}
                  </option>
                </select>
              </label>
              <UButton label="Change expiry" @click="changeExpiry()" />
              <label class="block"
                >New password
                <input
                  v-model="newPassword"
                  type="password"
                  maxlength="128"
                  autocomplete="new-password"
              /></label>
              <UButton
                label="Change password"
                :disabled="!newPassword"
                @click="changeExpiry(true)"
              />
              <UButton
                v-if="!project.sharingSettings.requirePasswords"
                label="Remove password"
                @click="changeExpiry(true, true)"
              />
            </div>
          </div>
        </div>
      </div>
    </template>
  </UModal>
</template>
