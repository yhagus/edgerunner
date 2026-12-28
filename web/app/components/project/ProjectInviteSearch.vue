<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { describeError } from '~/api/api-error'

type InvitableUser = Schemas['InvitableUser']

/** Finds the users who are not members of a Project yet, and invites them. */
const props = defineProps<{ projectId: string }>()
const emit = defineEmits<{ changed: [] }>()

const api = useApi()
const toast = useToast()
const lookup = useTemplateRef('lookup')
const search = ref('')

function findInvitableUsers(text: string): Promise<InvitableUser[]> {
  return unwrap(
    api.GET('/api/v1/projects/{projectId}/invitable-users', {
      params: { path: { projectId: props.projectId }, query: { search: text } },
    }),
  )
}

const invitedId = ref<string>()
const failure = ref<string>()
watch(search, () => (failure.value = undefined))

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
  await lookup.value?.refresh()
  invitedId.value = undefined
}
</script>

<template>
  <UserLookup
    ref="lookup"
    v-model:search="search"
    :lookup-key="`invitable-users-${projectId}`"
    list-label="People to invite"
    :find="findInvitableUsers"
    :min-length="2"
  >
    <template #notice>
      <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
    </template>
    <template #action="{ user }">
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
    </template>
    <template #empty="{ searched }">
      <UEmpty
        role="status"
        variant="naked"
        icon="i-lucide-user-search"
        :title="`Nobody to invite matches “${searched}”`"
        description="People who are members already, or whose account is not active, are left out."
      />
    </template>
  </UserLookup>
</template>
