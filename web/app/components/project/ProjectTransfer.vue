<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

type User = Schemas['InvitableUser']

/** Lets the owner of the open Project hand it over to one of its members. */
const api = useApi()
const project = useProject()
const projectId = project.value.id
const mayTransfer = computed(() => mayShareProject(project.value))

const { pickerOpen, confirmationOpen, recipient, handleChoose, changeOwner } = useOwnerChange(
  (userId) =>
    api.POST('/api/v1/projects/{projectId}/transfer', {
      params: { path: { projectId } },
      body: { userId },
    }),
)

function findRecipients(search: string): Promise<User[]> {
  return unwrap(
    api.GET('/api/v1/projects/{projectId}/transfer-recipients', {
      params: { path: { projectId }, query: { search } },
    }),
  )
}
</script>

<template>
  <!-- The confirmation stays when the user turns out not to be the owner any more, to say so. -->
  <div>
    <template v-if="mayTransfer">
      <UButton
        label="Transfer ownership"
        icon="i-lucide-arrow-right-left"
        color="neutral"
        variant="outline"
        @click="pickerOpen = true"
      />
      <ProjectOwnerPicker
        v-model:open="pickerOpen"
        title="Transfer ownership"
        description="Choose the member who gets this Project."
        :lookup-key="`transfer-recipients-${projectId}`"
        :find="findRecipients"
        empty-advice="A new owner has to be a member with an active account and a role that allows creating, changing and deleting Projects. Invite such a person, or ask an administrator to change the role of a member."
        @choose="handleChoose"
      />
    </template>
    <ConfirmModal
      v-model:open="confirmationOpen"
      :title="`Transfer this Project to ${recipient?.name}?`"
      description="They alone control its settings, sharing and deletion from then on. You stay a member, and only they can give the Project back. All Chat Threads and Test Runs keep their owners."
      confirm-label="Transfer"
      :error-messages="{
        AUTH_FORBIDDEN: 'You do not own this Project any more, so you cannot transfer it.',
        PROJECT_RECIPIENT_INELIGIBLE: `${recipient?.name} can no longer own this Project. Their membership, role or account has changed. Choose somebody else.`,
      }"
      :action="changeOwner"
    />
  </div>
</template>
