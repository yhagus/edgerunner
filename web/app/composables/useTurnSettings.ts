import { useLocalStorage } from '@vueuse/core'
import type { Schemas } from '~/api/api-client'

/**
 * What the next prompt runs with. The Target Environment and the branch
 * overrides are those of the thread, which the user can change on another device
 * too, until they choose others for this prompt.
 */
export function useTurnSettings(
  thread: () => Pick<ChatThread, 'targetEnvironmentId' | 'branchOverrides'> | undefined,
  turns: () => readonly ChatTurn[],
) {
  const { environments, error: environmentsError } = useTargetEnvironments()
  const { authProfiles, error: authProfilesError } = useAuthProfileChoices()
  const { profile: user } = useSession()
  const { can, askOwner } = useProjectPermissions()

  const chosenEnvironmentId = ref<string>()
  const environmentId = computed({
    get: () =>
      chosenEnvironmentId.value ??
      thread()?.targetEnvironmentId ??
      environments.value?.find((item) => item.isDefault)?.id ??
      environments.value?.[0]?.id ??
      '',
    set: (id) => (chosenEnvironmentId.value = id),
  })

  /** Refs by the ID of their Tracked Repository. */
  const chosenOverrides = ref<Record<string, string>>()
  const overrides = computed({
    get: () =>
      chosenOverrides.value ??
      Object.fromEntries(
        (thread()?.branchOverrides ?? []).map(({ repositoryId, ref: name }) => [
          repositoryId,
          name,
        ]),
      ),
    set: (refs) => (chosenOverrides.value = refs),
  })

  /** What this user sent last: in this thread, where old turns can be of others, or in this browser. */
  const lastInBrowser = useLocalStorage('chat-auth-profile', { authProfileId: '', model: '' })
  const last = computed(
    () =>
      turns().findLast((turn) => turn.user.id === user.value?.id && turn.authProfileId) ??
      lastInBrowser.value,
  )

  const chosenAuthProfileId = ref<string>()
  const authProfile = computed(() => {
    const choices = authProfiles.value ?? []
    const wantedId = chosenAuthProfileId.value ?? last.value.authProfileId
    return (
      choices.find(({ id }) => id === wantedId) ?? (choices.length === 1 ? choices[0] : undefined)
    )
  })
  const authProfileId = computed({
    get: () => authProfile.value?.id,
    set: (id) => (chosenAuthProfileId.value = id),
  })

  const chosenModel = ref<string>()
  const model = computed({
    get: () => {
      if (!authProfile.value) return undefined
      const { allowedModels, defaultModel, id } = authProfile.value
      const wanted = [chosenModel.value, last.value.authProfileId === id && last.value.model]
      return allowedModels.find((name) => wanted.includes(name)) ?? defaultModel
    },
    set: (name) => (chosenModel.value = name),
  })

  /** Whether the agent's browser waits before each action, so that people can follow it. */
  const isSlowMotion = ref(false)

  /** What the prompt still needs before it can be sent. */
  const missing = computed(() => {
    if (!environmentId.value) {
      const needsOwner = environments.value?.length === 0 && !can('target_environments:create')
      return needsOwner ? askOwner('add a Target Environment') : 'Choose a Target Environment.'
    }
    if (!authProfile.value) return 'Choose an Auth Profile.'
    return undefined
  })

  /** The part of the request that says what the turn runs with. */
  function request(): Schemas['ChatThreadServiceCreateChatTurnBody'] {
    // Leaves out what stays as the thread has it, so that a change on another device counts.
    return {
      authProfileId: authProfileId.value,
      model: model.value,
      ...(isSlowMotion.value && { slowMotionMs: slowMotionMilliseconds }),
      ...(chosenEnvironmentId.value && { targetEnvironmentId: chosenEnvironmentId.value }),
      ...(chosenOverrides.value && {
        branchOverrides: Object.entries(chosenOverrides.value).map(([repositoryId, name]) => ({
          repositoryId,
          ref: name,
        })),
      }),
    }
  }

  /** The thread and its turns now have what was chosen. */
  function handleSent() {
    lastInBrowser.value = { authProfileId: authProfileId.value ?? '', model: model.value ?? '' }
    chosenEnvironmentId.value = undefined
    chosenOverrides.value = undefined
  }

  return {
    environments,
    authProfiles,
    loadError: computed(() => environmentsError.value ?? authProfilesError.value),
    environmentId,
    overrides,
    authProfileId,
    model,
    isSlowMotion,
    missing,
    request,
    handleSent,
  }
}
