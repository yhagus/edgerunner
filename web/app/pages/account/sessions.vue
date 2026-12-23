<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { describeError } from '~/api/api-error'

type LoginSession = Schemas['SessionView']

definePageMeta({
  navigation: {
    section: 'account',
    label: 'Login Sessions',
    icon: 'i-lucide-monitor-smartphone',
    order: 10,
  },
})

const api = useApi()
const toast = useToast()

const { data, error, status, refresh } = useAsyncData(
  'login-sessions',
  () => unwrap(api.GET('/api/v1/auth/sessions')),
  { default: () => [] },
)
const otherSessions = computed(() => data.value.filter((session) => !session.current))

const wideOnly = { class: { th: 'hidden md:table-cell', td: 'hidden md:table-cell' } }
const columns: TableColumn<LoginSession>[] = [
  { id: 'device', header: 'Device', meta: { class: { td: 'whitespace-normal' } } },
  { accessorKey: 'ip', header: 'IP address', meta: wideOnly },
  { accessorKey: 'lastUsedAt', header: 'Last used' },
  { accessorKey: 'createdAt', header: 'Signed in', meta: wideOnly },
  { id: 'actions', header: () => h('span', { class: 'sr-only' }, 'Actions') },
]

const confirmsRevokingOthers = ref(false)
const revokingId = ref<string>()

async function handleRevoke(session: LoginSession) {
  revokingId.value = session.id
  try {
    await api.DELETE('/api/v1/auth/sessions/{id}', { params: { path: { id: session.id } } })
    toast.add({ title: `Signed out ${deviceName(session.userAgent)}`, color: 'success' })
  } catch (revokeError) {
    toast.add({
      title: 'The device is still signed in',
      description: describeError(revokeError),
      color: 'error',
    })
  } finally {
    revokingId.value = undefined
  }
  await refresh()
}

async function revokeOthers() {
  await api.DELETE('/api/v1/auth/sessions')
  await refresh()
  toast.add({ title: 'Signed out all other devices', color: 'success' })
}
</script>

<template>
  <AppPage title="Login Sessions">
    <template #actions>
      <UButton
        v-if="otherSessions.length > 0"
        label="Sign out other devices"
        color="neutral"
        variant="outline"
        @click="confirmsRevokingOthers = true"
      />
    </template>

    <p class="max-w-prose text-sm text-muted">
      Devices that are signed in to your account. Sign out any that you do not recognize.
    </p>

    <RequestError
      v-if="error"
      title="Your Login Sessions could not load"
      :error="error"
      @retry="refresh()"
    />
    <UTable
      v-else
      :data="data"
      :columns="columns"
      :loading="status === 'pending'"
      :get-row-id="(session) => session.id"
      caption="Your Login Sessions"
      class="rounded-md border border-default"
    >
      <template #loading>Loading your Login Sessions…</template>
      <template #device-cell="{ row: { original: session } }">
        <span class="flex flex-wrap items-center gap-2 text-highlighted">
          <span :title="session.userAgent ?? undefined">{{ deviceName(session.userAgent) }}</span>
          <UBadge v-if="session.current" label="This device" color="primary" variant="subtle" />
        </span>
      </template>
      <template #ip-cell="{ row: { original: session } }">
        <span class="font-mono text-xs">{{ session.ip ?? 'Unknown' }}</span>
      </template>
      <template #lastUsedAt-cell="{ row: { original: session } }">
        <NuxtTime :datetime="session.lastUsedAt" relative numeric="auto" title />
      </template>
      <template #createdAt-cell="{ row: { original: session } }">
        <NuxtTime :datetime="session.createdAt" date-style="medium" time-style="short" />
      </template>
      <template #actions-cell="{ row: { original: session } }">
        <div class="flex justify-end">
          <UButton
            v-if="!session.current"
            label="Sign out"
            :aria-label="`Sign out ${deviceName(session.userAgent)}`"
            color="neutral"
            variant="outline"
            size="xs"
            :loading="revokingId === session.id"
            @click="handleRevoke(session)"
          />
        </div>
      </template>
    </UTable>

    <ConfirmModal
      v-model:open="confirmsRevokingOthers"
      title="Sign out all other devices?"
      description="Everyone who uses your account elsewhere has to sign in again. This device stays signed in."
      confirm-label="Sign out devices"
      :action="revokeOthers"
    />
  </AppPage>
</template>
