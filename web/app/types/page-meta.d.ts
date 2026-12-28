import type { NavigationEntry } from '~/utils/navigation'
import type { Permission } from '~/utils/permission'

interface AccessMeta {
  /** The page is accessible without a dashboard session. */
  public?: boolean
  /** Permission that opening the page takes. Without one, being signed in is enough. */
  permission?: Permission
  /** The page is for signed-out visitors, such as sign-in. */
  signedOutOnly?: boolean
  /** Adds the page to the navigation of users who may open it. */
  navigation?: NavigationEntry
}

declare module '#app' {
  interface PageMeta extends AccessMeta {}
}

declare module 'vue-router' {
  interface RouteMeta extends AccessMeta {}
}
