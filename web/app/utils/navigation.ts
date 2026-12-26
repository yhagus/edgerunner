import type { RouteRecordNameGeneric } from 'vue-router'
import type { Permission } from './permission'

/**
 * Sections of the sidebar, plus `project`: the sidebar of an open Project, whose
 * pages live under `pages/projects/[projectId]/`.
 */
export type NavigationSection = 'general' | 'project' | 'administration' | 'account'

/** A page's place in the navigation, declared in its own `definePageMeta`. */
export interface NavigationEntry {
  section: NavigationSection
  label: string
  /** Written as a literal, because the build bundles the icons it finds. */
  icon: `i-${string}`
  /** Position in the section. Leave gaps of ten. */
  order: number
}

export interface NavigationItem {
  label: string
  icon: string
  to: { name: RouteRecordNameGeneric }
}

interface NavigableRoute {
  name?: RouteRecordNameGeneric
  meta: { permission?: Permission; navigation?: NavigationEntry }
}

/** Returns the pages of a section that the user may open, in order. */
export function navigationItems(
  routes: readonly NavigableRoute[],
  section: NavigationSection,
  can: (permission: Permission) => boolean,
): NavigationItem[] {
  return routes
    .flatMap(({ name, meta: { navigation, permission } }) => {
      if (navigation?.section !== section) return []
      if (permission && !can(permission)) return []
      return [{ name, navigation }]
    })
    .toSorted((a, b) => a.navigation.order - b.navigation.order)
    .map(({ name, navigation }) => ({
      label: navigation.label,
      icon: navigation.icon,
      to: { name },
    }))
}
