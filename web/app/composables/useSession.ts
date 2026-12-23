import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { ApiError } from '~/api/api-error'

export type Profile = Schemas['UserView']

/** The user's Login Session in this browser. */
export function useSession() {
  const nuxtApp = useNuxtApp()
  const { $api, $publicApi, $accessTokens } = nuxtApp
  /** Null when signed out, undefined until `restore` has found out. */
  const profile = useState<Profile | null | undefined>('session-profile')

  /** Picks up the Login Session of the refresh cookie, once per page load. */
  async function restore() {
    if (profile.value !== undefined) return
    try {
      profile.value = await unwrap($api.GET('/api/v1/auth/me'))
    } catch (error) {
      if (!(error instanceof ApiError) || error.status !== 401) throw error
      profile.value = null
    }
  }

  async function signIn({ email, password }: { email: string; password: string }) {
    const body = { email, password }
    const login = await unwrap($publicApi.POST('/api/v1/auth/login', { body }))
    $accessTokens.accept(login)
    profile.value = login.user
  }

  async function signOut() {
    await $api.POST('/api/v1/auth/logout', { body: {} })
    $accessTokens.forget()
    leaveTo('/login')
  }

  /** Updates what the user may do after an administrator changed it. */
  async function reloadProfile() {
    profile.value = await unwrap($api.GET('/api/v1/auth/me'))
  }

  /** Asks to sign in again after the API ended the Login Session. */
  function handleEnd() {
    if (!profile.value) return
    const { fullPath } = nuxtApp.$router.currentRoute.value
    leaveTo(`/login?${new URLSearchParams({ ended: 'true', redirect: fullPath })}`)
  }

  return { profile: readonly(profile), restore, signIn, signOut, reloadProfile, handleEnd }
}

/** Loads the page afresh, so that nothing of the previous user stays behind. */
function leaveTo(path: string) {
  window.location.assign(path)
}
