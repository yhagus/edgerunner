import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

export type AuthProfileChoice = Schemas['AuthProfileView'] & { scope: AuthProfileScope }

/** The Auth Profiles that the user may send a prompt with: their own and the shared ones. */
export function useAuthProfileChoices() {
  const api = useApi()
  const { can } = usePermissions()

  async function load(scope: AuthProfileScope): Promise<AuthProfileChoice[]> {
    if (!can(`${scope}_auth_profiles:read`)) return []
    const profiles = await unwrap(api.GET(`/api/v1/auth-profiles/${scope}`))
    return profiles.map((profile) => ({ ...profile, scope }))
  }

  const { data: authProfiles, error } = useAsyncData('auth-profile-choices', async () =>
    (await Promise.all([load('personal'), load('shared')])).flat(),
  )
  return { authProfiles, error }
}
