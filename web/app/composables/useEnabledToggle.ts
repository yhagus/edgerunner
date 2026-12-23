import { describeError } from '~/api/api-error'

interface Switchable {
  id: string
  name: string
  enabled: boolean
}

/** Switches a part of the Agent Profile on or off from its list. */
export function useEnabledToggle(
  save: (id: string, enabled: boolean) => Promise<unknown>,
  errorMessages?: Record<string, string>,
) {
  const toast = useToast()
  const togglingId = ref<string>()

  async function toggle({ id, name, enabled }: Switchable) {
    togglingId.value = id
    try {
      await save(id, !enabled)
      // The next click must not start from the state before this one.
      await reloadAgentProfile()
    } catch (error) {
      toast.add({
        title: enabled ? `${name} is still on` : `${name} is still off`,
        description: describeError(error, errorMessages),
        color: 'error',
      })
    } finally {
      togglingId.value = undefined
    }
  }

  return { togglingId, toggle }
}
