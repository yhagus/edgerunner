import type { Schemas } from '~/api/api-client'

type User = Schemas['InvitableUser']

/**
 * Gives the open Project to another owner: the user chooses somebody in a
 * `<ProjectOwnerPicker>`, then confirms in a `<ConfirmModal>`. `save` sends the
 * choice to the API.
 */
export function useOwnerChange(save: (userId: string) => Promise<unknown>) {
  const toast = useToast()
  const refreshProject = useProjectRefresh()

  const pickerOpen = ref(false)
  const confirmationOpen = ref(false)
  const recipient = ref<User>()

  function handleChoose(user: User) {
    recipient.value = user
    confirmationOpen.value = true
  }

  async function changeOwner() {
    if (!recipient.value) return
    const { id, name } = recipient.value
    try {
      await save(id)
    } finally {
      // A refusal means that this page is outdated.
      await refreshProject()
    }
    toast.add({ title: `${name} now owns this Project`, color: 'success' })
  }

  return { pickerOpen, confirmationOpen, recipient, handleChoose, changeOwner }
}
