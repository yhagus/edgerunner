import type { NavigationSection } from '~/utils/navigation'
import { navigationItems } from '~/utils/navigation'

/** The entries of a navigation section that the current user may open, in the open Project for `project`. */
export function useNavigation(section: NavigationSection) {
  const router = useRouter()
  const { can } = section === 'project' ? useProjectPermissions() : usePermissions()
  return computed(() => navigationItems(router.getRoutes(), section, can))
}
