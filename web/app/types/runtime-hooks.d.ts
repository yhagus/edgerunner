import type { HookResult } from '@nuxt/schema'

declare module '#app' {
  interface RuntimeNuxtHooks {
    /**
     * The API refused something inside a Project with 403 or 404, so the user
     * may have lost their access to it.
     */
    'project:refusal': (projectId: string) => HookResult
  }
}
