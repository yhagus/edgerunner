<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

type Member = Schemas['ProjectMemberView']

/**
 * Shows who takes part in the Project. Its owner invites and removes people
 * here, and can transfer the Project to one of them.
 */
definePageMeta({
  permission: 'projects:read',
  navigation: { section: 'project', label: 'Project Members', icon: 'i-lucide-users', order: 80 },
})

const api = useApi()
const toast = useToast()
const project = useProject()
const projectId = project.value.id
const mayShare = computed(() => mayShareProject(project.value))

const {
  data: members,
  error,
  refresh,
} = useAsyncData(`project-members-${projectId}`, () =>
  unwrap(api.GET('/api/v1/projects/{projectId}/members', { params: { path: { projectId } } })),
)
// A change of owner reloads the Project, and changes this list too.
watch(project, () => refresh())

const inviteOpen = ref(false)
const removalOpen = ref(false)
const removedMember = ref<Member>()

function handleRemove(member: Member) {
  removedMember.value = member
  removalOpen.value = true
}

async function removeMember() {
  if (!removedMember.value) return
  const { id: userId, name } = removedMember.value.user
  try {
    await api.DELETE('/api/v1/projects/{projectId}/members/{userId}', {
      params: { path: { projectId, userId } },
    })
  } finally {
    // A refusal means that this list is outdated.
    await refresh()
  }
  toast.add({ title: `Removed ${name}`, color: 'success' })
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex items-end justify-between gap-4 max-sm:flex-col max-sm:items-start">
      <p class="max-w-prose text-sm text-muted">
        People who take part in this Project. What each of them can do also depends on their role.
      </p>
      <div class="flex shrink-0 flex-wrap gap-2">
        <ProjectTransfer />
        <UButton
          v-if="mayShare"
          label="Invite member"
          icon="i-lucide-user-plus"
          @click="inviteOpen = true"
        />
      </div>
    </div>

    <RequestError
      v-if="error"
      title="The members could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!members" role="status" aria-label="Loading members">
      <USkeleton class="h-32 w-full" />
    </div>
    <UEmpty
      v-else-if="members.length === 0"
      variant="outline"
      icon="i-lucide-users"
      title="No members"
      description="This Project has no owner, and is shared with nobody."
    />
    <ul
      v-else
      role="list"
      aria-label="Members"
      class="divide-y divide-default rounded-md border border-default"
    >
      <ProjectMemberItem
        v-for="member in members"
        :key="member.user.id"
        :member="member"
        @remove="handleRemove(member)"
      />
    </ul>

    <ProjectInviteModal
      v-if="mayShare"
      v-model:open="inviteOpen"
      :project-id="projectId"
      @changed="refresh()"
    />
    <ConfirmModal
      v-model:open="removalOpen"
      :title="`Remove ${removedMember?.user.name}?`"
      description="They lose access to this Project at once, though administrators can still read it. Their running chats and Test Runs stop, and their Scheduled Runs are suspended until somebody enables them again. Everything they made here is kept, including their private Chat Threads. They find it again if you invite them again."
      confirm-label="Remove"
      :error-messages="{
        AUTH_FORBIDDEN: 'Only the owner of the Project can remove members.',
        NOT_FOUND: 'They are not a member any more.',
        PROJECT_OWNER_NOT_REMOVABLE: 'They own this Project now, so they cannot be removed.',
      }"
      :action="removeMember"
    />
  </div>
</template>
