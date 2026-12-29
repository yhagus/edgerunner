<script setup lang="ts">
import { unwrap } from '~/api/api-client'
import type { Schemas } from '~/api/api-client'

definePageMeta({
  permission: 'projects:read',
  navigation: { section: 'project', label: 'Shared Reports', icon: 'i-lucide-share-2', order: 80 },
})
const project = useProject()
const api = useApi()
const { readFinding } = useQaFindings()
const findings = ref<Record<string, QaFinding>>({})
async function openFinding(id: string) {
  try {
    findings.value[id] = await readFinding(id)
  } catch (cause) {
    actionError.value = cause
  }
}
const search = ref('')
const state = ref('all')
const actionError = ref<unknown>()
const { data, error, refresh } = await useAsyncData(`shared-reports-${project.value.id}`, () =>
  unwrap(
    api.GET('/api/v1/projects/{id}/shared-reports', { params: { path: { id: project.value.id } } }),
  ),
)
const items = computed(() =>
  (data.value ?? []).filter((item) => {
    const query = search.value.trim().toLowerCase()
    return (
      (state.value === 'all' || item.status === state.value) &&
      (!query ||
        `${item.title} ${item.internalName} ${item.publisher}`.toLowerCase().includes(query))
    )
  }),
)
const expiry = ref<Record<string, number>>({})
const passwords = ref<Record<string, string>>({})
const expiryOptions = computed(() => {
  const options = [1, 7, 30, 90].filter(
    (days) => days <= project.value.sharingSettings.maxExpiryDays,
  )
  if (project.value.access.relationship === 'owner' && project.value.sharingSettings.allowPermanent)
    options.unshift(0)
  return options
})
async function revoke(id: string) {
  if (
    !window.confirm('Permanently revoke this link? Recipients will no longer be able to open it.')
  )
    return
  actionError.value = undefined
  try {
    await api.POST('/api/v1/projects/{id}/shared-reports/{shareId}/revoke', {
      params: { path: { id: project.value.id, shareId: id } },
      body: {},
    })
    await refresh()
  } catch (cause) {
    actionError.value = cause
  }
}
async function changeAccess(item: Schemas['SharedReport'], password = false) {
  actionError.value = undefined
  try {
    const body = password
      ? { password: passwords.value[item.id] ?? '' }
      : { expiryDays: expiry.value[item.id] ?? project.value.sharingSettings.defaultExpiryDays }
    if (item.sourceType === 'finding') {
      await unwrap(
        api.PATCH('/api/v1/projects/{projectId}/qa-findings/{id}/shared-reports/{shareId}', {
          params: { path: { projectId: project.value.id, id: item.sourceId, shareId: item.id } },
          body,
        }),
      )
    } else {
      await unwrap(
        api.PATCH('/api/v1/projects/{projectId}/shared-reports/{id}', {
          params: { path: { projectId: project.value.id, id: item.id } },
          body,
        }),
      )
    }
    passwords.value[item.id] = ''
    await refresh()
  } catch (cause) {
    actionError.value = cause
  }
}
async function copy(url: string) {
  await navigator.clipboard.writeText(url)
}
</script>

<template>
  <section class="space-y-5">
    <div>
      <h2 class="text-xl font-semibold">Shared Reports</h2>
      <p class="text-sm text-muted">Manage links published in this Project.</p>
    </div>
    <RequestError
      v-if="error || actionError"
      title="Shared Reports could not be updated"
      :error="error || actionError"
      @retry="refresh"
    />
    <div class="flex flex-wrap gap-3">
      <label
        >Search <input v-model="search" class="rounded border border-default p-2" type="search"
      /></label>
      <label
        >State
        <select v-model="state" class="rounded border border-default p-2">
          <option value="all">All</option>
          <option value="active">Active</option>
          <option value="expired">Expired</option>
          <option value="revoked">Revoked</option>
        </select></label
      >
    </div>
    <p v-if="!items.length" class="text-muted">No Shared Reports found.</p>
    <article
      v-for="item in items"
      :key="item.id"
      class="space-y-3 rounded border border-default p-4"
    >
      <h3 class="font-semibold">{{ item.title }}</h3>
      <p>
        Private link name: {{ item.internalName || 'Unnamed' }} · Publisher: {{ item.publisher }}
      </p>
      <p>
        Status: {{ item.status }} · Expires:
        {{ item.expiresAt ? new Date(item.expiresAt).toLocaleString() : 'Never' }}
      </p>
      <p>
        Views: {{ item.viewCount || 0
        }}<span v-if="item.firstViewedAt">
          · First: {{ new Date(item.firstViewedAt).toLocaleString() }} · Last:
          {{ item.lastViewedAt ? new Date(item.lastViewedAt).toLocaleString() : '—' }}</span
        >
      </p>
      <p>Downloads: {{ item.downloadCount || 0 }}</p>
      <details>
        <summary class="cursor-pointer">Management history</summary>
        <ol class="space-y-1 text-sm">
          <li v-for="(event, index) in item.history" :key="index">
            {{ new Date(event.occurredAt).toLocaleString() }} · {{ event.actor }} ·
            {{ event.action.replace('share_link.', '').replaceAll('_', ' ') }}
            <span v-if="event.cause">({{ event.cause.replaceAll('_', ' ') }})</span>
          </li>
        </ol>
      </details>
      <div v-if="item.owned && item.url && item.status !== 'revoked'" class="flex flex-wrap gap-3">
        <TestRunPublicationDraft
          v-if="item.sourceType === 'test_run'"
          :project-id="project.id"
          :source-id="item.sourceId"
          :replace-id="item.id"
          :renew="item.status === 'expired'"
          @published="refresh()"
        />
        <template v-else-if="item.sourceType === 'finding'">
          <QaFindingPublicationDraft
            v-if="findings[item.sourceId]"
            :finding="findings[item.sourceId]!"
            :project-id="project.id"
            :source-id="item.sourceId"
            :replace-id="item.id"
            :renew="item.status === 'expired'"
            @published="refresh()"
          />
          <button v-else type="button" @click="openFinding(item.sourceId)">
            Load finding for update
          </button>
        </template>
        <a :href="item.url" target="_blank" rel="noopener noreferrer">Open report</a>
        <button type="button" @click="copy(item.url)">Copy link</button>
        <label
          >New expiry
          <select v-model.number="expiry[item.id]" class="rounded border border-default p-1">
            <option v-for="days in expiryOptions" :key="days" :value="days">
              {{ days ? `${days} days` : 'Never' }}
            </option>
          </select></label
        >
        <button type="button" @click="changeAccess(item)">Change expiry</button>
        <label
          >New password
          <input
            v-model="passwords[item.id]"
            type="password"
            class="rounded border border-default p-1"
        /></label>
        <button type="button" @click="changeAccess(item, true)">Change password</button>
      </div>
      <button v-if="item.status !== 'revoked'" type="button" @click="revoke(item.id)">
        Revoke link
      </button>
    </article>
  </section>
</template>
