<script setup lang="ts">
import { refDebounced } from '@vueuse/core'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { describeError } from '~/api/api-error'

type InvitableUser = Schemas['InvitableUser']

/** Finds the users who are not members of a Project yet, and invites them. */
const props = defineProps<{ projectId: string }>()
const emit = defineEmits<{ changed: [] }>()

// The API's limits, see api/project/v1/project_member.proto.
const searchLength = { min: 2, max: 100 }
const resultLimit = 10
const searchDelayMilliseconds = 250

const api = useApi()
const toast = useToast()

const typed = ref('')
const wanted = computed(() => typed.value.trim())
const search = refDebounced(wanted, searchDelayMilliseconds)

const { data, error, refresh } = useAsyncData(
  `invitable-users-${props.projectId}`,
  async () => {
    const searched = search.value
    if (searched.length < searchLength.min) return { searched, users: [] }
    const users = await unwrap(
      api.GET('/api/v1/projects/{projectId}/invitable-users', {
        params: { path: { projectId: props.projectId }, query: { search: searched } },
      }),
    )
    return { searched, users }
  },
  { watch: [search] },
)
/** Undefined until the answer for the typed text is there. */
const users = computed(() => (data.value?.searched === wanted.value ? data.value.users : undefined))

const invitedId = ref<string>()
const failure = ref<string>()
watch(typed, () => (failure.value = undefined))

async function handleInvite({ id, name }: InvitableUser) {
  invitedId.value = id
  failure.value = undefined
  try {
    await api.POST('/api/v1/projects/{projectId}/members', {
      params: { path: { projectId: props.projectId } },
      body: { userId: id },
    })
    toast.add({ title: `${name} is now a member`, color: 'success' })
  } catch (inviteError) {
    failure.value = describeError(inviteError, {
      AUTH_FORBIDDEN: 'Only the owner of the Project can invite people.',
      PROJECT_MEMBER_EXISTS: `${name} is a member already.`,
      VALIDATION_FAILED: `${name} can no longer be invited, because their account is not active.`,
    })
  }
  emit('changed')
  await refresh()
  invitedId.value = undefined
}
</script>

<template>
  <div class="space-y-4">
    <UFormField label="Name or email address">
      <UInput
        v-model="typed"
        type="search"
        icon="i-lucide-search"
        autocomplete="off"
        autofocus
        :maxlength="searchLength.max"
        class="w-full"
      />
    </UFormField>

    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />

    <p v-if="wanted.length < searchLength.min" class="text-sm text-muted">
      Type at least {{ searchLength.min }} characters to find somebody.
    </p>
    <RequestError v-else-if="error" title="The search failed" :error="error" @retry="refresh()" />
    <p v-else-if="!users" role="status" class="text-sm text-muted">Searching…</p>
    <UEmpty
      v-else-if="users.length === 0"
      role="status"
      variant="naked"
      icon="i-lucide-user-search"
      :title="`Nobody to invite matches “${wanted}”`"
      description="People who are members already, or whose account is not active, are left out."
    />
    <template v-else>
      <ul
        role="list"
        aria-label="People to invite"
        class="divide-y divide-default rounded-md border border-default"
      >
        <li
          v-for="user in users"
          :key="user.id"
          class="flex items-center justify-between gap-4 p-3"
        >
          <div class="min-w-0 text-sm">
            <p class="font-medium wrap-anywhere text-highlighted">{{ user.name }}</p>
            <p class="wrap-anywhere text-muted">{{ user.email }}</p>
          </div>
          <UButton
            class="shrink-0"
            label="Invite"
            :aria-label="`Invite ${user.name}`"
            color="neutral"
            variant="outline"
            :loading="invitedId === user.id"
            :disabled="invitedId !== undefined"
            @click="handleInvite(user)"
          />
        </li>
      </ul>
      <p v-if="users.length === resultLimit" class="text-xs text-muted">
        Only the first {{ resultLimit }} people are shown. Type more to narrow the search.
      </p>
    </template>
  </div>
</template>
