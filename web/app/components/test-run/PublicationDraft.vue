<script setup lang="ts">
import { unwrap } from '~/api/api-client'

const props = defineProps<{ projectId: string; sourceId: string }>()
const api = useApi()
const project = useProject()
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
const reviewed = ref(false)
const revision = ref('')
const textIssues = ref<{ section: string; blocked: boolean }[]>([])
const acknowledgePersonalInformation = ref(false)
const error = ref('')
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
          params: { path },
        }),
      ),
      unwrap(
        api.GET('/api/v1/projects/{projectId}/test-runs/{id}/report-preview', { params: { path } }),
      ),
    ])
    Object.assign(draft, {
      internalName: saved.internalName,
      title: saved.title,
      summary: saved.summary,
      limitations: saved.limitations,
      recommendation: saved.recommendation,
    })
    revision.value = saved.revision
    reviewed.value = saved.reviewed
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
  const body = { ...draft }
  saving.value = true
  pending = pending
    .catch(() => {})
    .then(async () => {
      try {
        const saved = await unwrap(
          api.PUT('/api/v1/projects/{projectId}/test-runs/{id}/publication-draft', {
            params: { path },
            body,
          }),
        )
        revision.value = saved.revision
        textIssues.value = saved.textIssues ?? []
        reviewed.value = JSON.stringify(body) === JSON.stringify({ ...draft }) && saved.reviewed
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
        body: { revision: revision.value, expiryDays: expiryDays.value },
      }),
    )
    publishedURL.value = result.url
    publishedID.value = result.id
    expiresAt.value = result.expiresAt ?? ''
    error.value = ''
  } catch {
    error.value =
      'The report could not be published. Check the expiry and your access, then review again.'
  } finally {
    publishing.value = false
  }
}
async function changeExpiry() {
  try {
    const result = await unwrap(
      api.PATCH('/api/v1/projects/{projectId}/shared-reports/{id}', {
        params: { path: { projectId: props.projectId, id: publishedID.value } },
        body: { expiryDays: expiryDays.value },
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
          <TestRunRecipientReport :report="report" :draft="draft" />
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
          <UButton label="Confirm review" :disabled="saving || reviewed" @click="confirmReview" />
          <UButton label="Publish" :disabled="saving || !reviewed || publishing" @click="publish" />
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
              <UButton label="Change expiry" @click="changeExpiry" />
            </div>
          </div>
        </div>
      </div>
    </template>
  </UModal>
</template>
