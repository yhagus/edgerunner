<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

type User = Schemas['InvitableUser']

/**
 * Says that the open Project has no active owner. Administrators assign
 * another one here, also when they are not members.
 */
const api = useApi()
const toast = useToast()
const project = useProject()
const refreshProject = useProjectRefresh()
const { isAdministrator } = usePermissions()
const projectId = project.value.id
const mayRecover = computed(() => project.value.ownershipUnresolved && isAdministrator.value)

const cause = computed(() => {
  const { owner } = project.value
  return owner
    ? {
        title: 'The account of its owner is deactivated',
        description: `${owner.name} cannot manage this Project any more.`,
      }
    : { title: 'This Project has no owner', description: 'Nobody can manage it.' }
})
const advice = computed(() =>
  mayRecover.value
    ? 'Until you assign a new owner, its settings and members cannot change.'
    : 'Ask an administrator to assign a new owner.',
)

const pickerOpen = ref(false)
const confirmationOpen = ref(false)
const recipient = ref<User>()

const consequences = computed(() => {
  const { owner } = project.value
  return [
    'They alone control its settings, sharing and deletion from then on.',
    ...(owner ? [`${owner.name} stays a member.`] : []),
    'All Chat Threads and Test Runs keep their owners.',
  ].join(' ')
})

function findRecipients(search: string): Promise<User[]> {
  return unwrap(
    api.GET('/api/v1/projects/{projectId}/recovery-recipients', {
      params: { path: { projectId }, query: { search } },
    }),
  )
}

function handleChoose(user: User) {
  recipient.value = user
  confirmationOpen.value = true
}

async function assignOwner() {
  if (!recipient.value) return
  const { id: userId, name } = recipient.value
  try {
    await api.POST('/api/v1/projects/{projectId}/recover', {
      params: { path: { projectId } },
      body: { userId },
    })
  } finally {
    // A refusal means that this page is outdated.
    await refreshProject()
  }
  toast.add({ title: `${name} now owns this Project`, color: 'success' })
}
</script>

<template>
  <!-- The confirmation stays when the Project turns out to have a working owner, to say so. -->
  <div>
    <section v-if="project.ownershipUnresolved" aria-label="Ownership" class="px-4 pb-3 sm:px-6">
      <UAlert
        color="warning"
        variant="subtle"
        icon="i-lucide-user-x"
        :title="cause.title"
        :description="`${cause.description} ${advice}`"
        :ui="{ title: 'text-highlighted', description: 'text-default' }"
        :actions="
          mayRecover
            ? [
                {
                  label: 'Assign an owner',
                  color: 'neutral',
                  variant: 'outline',
                  onClick: () => (pickerOpen = true),
                },
              ]
            : []
        "
      />
    </section>
    <ProjectOwnerPicker
      v-if="mayRecover"
      v-model:open="pickerOpen"
      title="Assign an owner"
      description="Choose who gets this Project. They need not be a member yet."
      :lookup-key="`recovery-recipients-${projectId}`"
      :find="findRecipients"
      :min-length="2"
      empty-advice="A new owner needs an active account and a role that allows creating, changing and deleting Projects."
      @choose="handleChoose"
    />
    <ConfirmModal
      v-model:open="confirmationOpen"
      :title="`Give this Project to ${recipient?.name}?`"
      :description="consequences"
      confirm-label="Assign"
      confirm-color="primary"
      :error-messages="{
        AUTH_FORBIDDEN: 'Only administrators can assign an owner.',
        PROJECT_HAS_OWNER: 'This Project has a working owner again, so it was not reassigned.',
        PROJECT_RECIPIENT_INELIGIBLE: `${recipient?.name} can no longer own this Project. Their role or account has changed. Choose somebody else.`,
      }"
      :action="assignOwner"
    />
  </div>
</template>
