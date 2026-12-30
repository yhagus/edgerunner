<script setup lang="ts">
import { unwrap } from '~/api/api-client'
import type { Schemas } from '~/api/api-client'
const props = defineProps<{
  renew?: boolean
  replaceId?: string
  projectId: string
  sourceId: string
  finding: QaFinding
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
const path = { projectId: props.projectId, id: props.sourceId }
const open = ref(false),
  loaded = ref(false),
  saving = ref(false),
  reviewed = ref(false)
const revision = ref(''),
  error = ref(''),
  step = ref('Content'),
  publishedURL = ref('')
const publishedID = ref('')
const expiresAt = ref('')
const managing = ref(false)
const acknowledge = ref(false)
const issues = ref<{ section: string; blocked: boolean }[]>([])
const password = ref('')
const newPassword = ref('')
const expiryDays = ref(project.value.sharingSettings.defaultExpiryDays)
const expiryChoices = computed(() => {
  const values = [1, 7, 30, 90].filter((d) => d <= project.value.sharingSettings.maxExpiryDays)
  if (project.value.access.relationship === 'owner' && project.value.sharingSettings.allowPermanent)
    values.push(0)
  return values
})
const draft = reactive({
  internalName: '',
  title: '',
  description: '',
  steps: [] as string[],
  environment: '',
  expected: '',
  actual: '',
  relatedRunId: '',
})
const relatedRun = ref<Schemas['SharedFindingRunSummary'] | null>(null)
const preview = computed(() => ({
  ...draft,
  severity: props.finding.severity,
  status: props.finding.status,
}))
let timer: ReturnType<typeof setTimeout> | undefined
let pending = Promise.resolve(),
  version = 0
async function load() {
  loaded.value = false
  try {
    const saved = await unwrap(
      api.GET('/api/v1/projects/{projectId}/qa-findings/{id}/publication-draft', {
        params: { path, query: { replaceId: props.replaceId } },
      }),
    )
    restoreEvidence(saved.evidence)
    Object.assign(draft, {
      internalName: saved.internalName,
      title: saved.title,
      description: saved.description,
      steps: saved.steps ?? [],
      environment: saved.environment,
      expected: saved.expected,
      actual: saved.actual,
      relatedRunId: saved.relatedRunId,
    })
    revision.value = saved.revision
    reviewed.value = saved.reviewed && !props.replaceId && !saved.evidence
    issues.value = saved.textIssues ?? []
    if (props.finding.testRun?.available) {
      try {
        const run = await unwrap(
          api.GET('/api/v1/projects/{projectId}/test-runs/{id}/report-preview', {
            params: { path: { projectId: props.projectId, id: props.finding.testRun.id } },
          }),
        )
        relatedRun.value = { status: run.status, counts: run.counts, durationMs: run.durationMs }
      } catch {
        relatedRun.value = null
      }
    }
    await nextTick()
    loaded.value = true
  } catch {
    error.value = 'The draft could not be loaded.'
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
          api.PUT('/api/v1/projects/{projectId}/qa-findings/{id}/publication-draft', {
            params: { path },
            body: { ...body, replaceId: props.replaceId },
          }),
        )
        revision.value = saved.revision
        issues.value = saved.textIssues ?? []
        reviewed.value =
          JSON.stringify(body) === JSON.stringify({ ...draft, evidence: evidence.value }) &&
          saved.reviewed &&
          !evidence.value.images.length &&
          !evidence.value.videos.length
        error.value = ''
      } catch {
        error.value = 'The draft could not be saved.'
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
    acknowledge.value = false
    version++
    clearTimeout(timer)
    timer = setTimeout(() => {
      timer = undefined
      save()
    }, 400)
  },
  { deep: true },
)
watch(open, (value) => {
  if (value && !loaded.value) load()
})
async function review() {
  if (timer) {
    clearTimeout(timer)
    timer = undefined
    save()
  }
  if (!revision.value && !saving.value) save()
  await pending
  if (error.value || !revision.value) return
  const rev = revision.value,
    current = version
  try {
    const result = await unwrap(
      api.POST('/api/v1/projects/{projectId}/qa-findings/{id}/publication-draft/review', {
        params: { path },
        body: {
          revision: rev,
          acknowledgePersonalInformation: acknowledge.value,
          branding: previewBranding.value,
          evidence: evidence.value,
          replaceId: props.replaceId,
        },
      }),
    )
    if (version === current && revision.value === rev) {
      reviewed.value = result.reviewed
      issues.value = result.textIssues ?? []
    }
  } catch {
    reviewed.value = false
    error.value = 'The draft changed or could not be reviewed.'
  }
}
async function publish() {
  try {
    const result = await unwrap(
      api.POST('/api/v1/projects/{projectId}/qa-findings/{id}/publication-draft/publish', {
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
    error.value = 'The report could not be published. Check your access and review again.'
  }
}
async function changeExpiry(changePassword = false, removePassword = false) {
  try {
    const result = await unwrap(
      api.PATCH('/api/v1/projects/{projectId}/qa-findings/{id}/shared-reports/{shareId}', {
        params: { path: { ...path, shareId: publishedID.value } },
        body: changePassword
          ? { password: removePassword ? '' : newPassword.value }
          : { expiryDays: expiryDays.value },
      }),
    )
    expiresAt.value = result.expiresAt ?? ''
    error.value = ''
  } catch {
    error.value = 'The expiry could not be changed.'
  }
}
async function copyLink() {
  await navigator.clipboard.writeText(publishedURL.value)
}
</script>
<template>
  <UModal v-model:open="open" title="Share QA Finding" description="Private publication draft">
    <UButton
      :label="renew ? 'Review and renew' : replaceId ? 'Update report' : 'Share'"
      icon="i-lucide-share-2"
    />
    <template #body>
      <p v-if="policyNotice" role="status">{{ policyNotice }}</p>
      <p v-if="error" role="alert">{{ error }}</p>
      <p v-if="!loaded && !error">Loading draft…</p>
      <div v-if="loaded" class="space-y-4">
        <nav aria-label="Draft steps" class="flex gap-2">
          <UButton
            v-for="name in ['Content', 'Evidence', 'Access', 'Preview']"
            :key="name"
            :label="name"
            :variant="step === name ? 'solid' : 'outline'"
            @click="selectStep(name)"
          />
        </nav>
        <p>{{ saving ? 'Saving…' : 'Changes save automatically.' }}</p>
        <div v-if="step === 'Content'" class="space-y-3">
          <details v-if="replaceId">
            <summary>Compare with current QA Finding</summary>
            <p>{{ finding.title }} · {{ finding.status }} · {{ finding.severity }}</p>
            <p class="whitespace-pre-wrap">{{ finding.description }}</p>
            <ol class="list-decimal pl-5">
              <li v-for="(text, i) in finding.steps" :key="i">{{ text }}</li>
            </ol>
          </details>
          <label class="block"
            >Title<input v-model="draft.title" class="w-full rounded border p-2"
          /></label>
          <label class="block"
            >Description<textarea v-model="draft.description" class="w-full rounded border p-2" />
          </label>
          <label v-for="(_, index) in draft.steps" :key="index" class="block"
            >Step {{ index + 1
            }}<textarea v-model="draft.steps[index]" class="w-full rounded border p-2" />
          </label>
          <label class="block"
            >Expected behavior (optional)<textarea
              v-model="draft.expected"
              class="w-full rounded border p-2"
            />
          </label>
          <label class="block"
            >Actual behavior (optional)<textarea
              v-model="draft.actual"
              class="w-full rounded border p-2"
            />
          </label>
          <label v-if="relatedRun && finding.testRun" class="block"
            ><input
              v-model="draft.relatedRunId"
              type="checkbox"
              :true-value="finding.testRun.id"
              false-value=""
            />
            Include related Test Run summary</label
          >
          <div v-else-if="finding.testRun || draft.relatedRunId">
            <p>Related Test Run summary is unavailable.</p>
            <UButton
              v-if="draft.relatedRunId"
              label="Remove unavailable summary"
              @click="draft.relatedRunId = ''"
            />
          </div>
        </div>
        <PublicationEvidence
          v-else-if="step === 'Evidence'"
          v-model="evidence"
          v-model:previews="previews"
          v-model:recordings="recordings"
          :finding="finding"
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
            >Internal name<input
              v-model="draft.internalName"
              class="w-full rounded border p-2" /></label
          ><label
            >Expires<select v-model.number="expiryDays">
              <option v-for="days in expiryChoices" :key="days" :value="days">
                {{ days === 0 ? 'Never' : `${days} days` }}
              </option>
            </select></label
          >
        </div>
        <div v-else class="space-y-4">
          <QaFindingRecipientReport
            :branding="previewBranding"
            :report="preview"
            :related-run="draft.relatedRunId ? relatedRun : null"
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
          <ul v-if="issues.length">
            <li v-for="issue in issues" :key="issue.section">
              {{ sensitiveSectionLabel(issue.section) }}:
              {{
                issue.blocked
                  ? 'Remove sensitive text before review.'
                  : 'Review possible personal information.'
              }}
            </li>
          </ul>
          <label v-if="issues.some((i) => !i.blocked)"
            ><input v-model="acknowledge" type="checkbox" /> I reviewed the possible personal
            information.</label
          >
          <div class="flex gap-2">
            <UButton
              label="Confirm review"
              :disabled="
                saving ||
                reviewed ||
                (evidence.images.length + evidence.videos.length > 0 && !evidence.confirmed)
              "
              @click="review"
            /><UButton
              :label="renew ? 'Republish and renew' : replaceId ? 'Republish' : 'Publish'"
              :disabled="saving || !reviewed"
              @click="publish"
            />
          </div>
          <div v-if="publishedURL">
            <UButton label="Copy link" @click="copyLink" /><a
              :href="publishedURL"
              target="_blank"
              rel="noopener noreferrer"
              >Open report</a
            >
            <UButton label="Manage link" @click="managing = !managing" />
            <div v-if="managing">
              <p>Expires: {{ expiresAt ? new Date(expiresAt).toLocaleString() : 'Never' }}</p>
              <label
                >New expiry<select v-model.number="expiryDays">
                  <option v-for="days in expiryChoices" :key="days" :value="days">
                    {{ days === 0 ? 'Never' : `${days} days` }}
                  </option>
                </select></label
              >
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
