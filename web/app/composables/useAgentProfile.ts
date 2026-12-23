import { unwrap } from '~/api/api-client'

const agentProfileKey = 'agent-profile'

/** The signed-in user's own Agent Profile. */
export function useAgentProfile() {
  const api = useApi()
  return useAsyncData(agentProfileKey, () => unwrap(api.GET('/api/v1/agent-profile')))
}

/** Shows a change of the Agent Profile on every open screen. */
export function reloadAgentProfile(): Promise<void> {
  return refreshNuxtData(agentProfileKey)
}
