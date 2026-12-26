import type { LocationQuery } from 'vue-router'

// Keep Explorer's ref, path and view separate from the host page's filters.
// Full-page links (including copied permalinks) keep their original URLs.
export function useExplorerNavigation() {
  const route = useRoute()
  const expanded = computed(
    () =>
      route.name === 'projects-projectId-explorer' ||
      route.name === 'projects-projectId-tracked-repositories',
  )
  const docked = computed(() => !expanded.value && route.query.explorer === '1')
  const prefix = 'explorer_'
  const pageQuery = computed(() =>
    Object.fromEntries(
      Object.entries(route.query).filter(([key]) => key !== 'explorer' && !key.startsWith(prefix)),
    ),
  )
  const query = computed((): LocationQuery => {
    if (!docked.value) return route.query
    return Object.fromEntries(
      Object.entries(route.query)
        .filter(([key]) => key.startsWith(prefix))
        .map(([key, value]) => [key.slice(prefix.length), value]),
    )
  })

  function link(projectId: string, repositoryId: string, view: ExplorerView) {
    const target = explorerLink(projectId, repositoryId, view)
    if (!docked.value) return target
    return { path: route.path, query: dockQuery(pageQuery.value, target.query), hash: route.hash }
  }

  function dockQuery(host: LocationQuery, fields: LocationQuery) {
    const prefixed = Object.entries(fields).map(([key, value]) => [prefix + key, value])
    return { ...host, explorer: '1', ...Object.fromEntries(prefixed) }
  }

  // Keep the workspace out of shareable Explorer URLs.
  const host = useState<{ path: string; query: LocationQuery; hash: string }>(
    `explorer-host-${route.params.projectId}`,
  )
  function rememberHost() {
    host.value = { path: route.path, query: pageQuery.value, hash: route.hash }
  }

  const sections = useNavigation('project')
  const minimizeTo = computed(() => {
    if (host.value) return { ...host.value, query: dockQuery(host.value.query, query.value) }
    const first = sections.value[0]
    if (first) return { ...first.to, params: route.params, query: dockQuery({}, query.value) }
  })

  function toggle(open: boolean) {
    return navigateTo(
      {
        path: route.path,
        query: open ? { ...pageQuery.value, explorer: '1' } : pageQuery.value,
        hash: route.hash,
      },
      { replace: true },
    )
  }

  return { expanded, docked, query, link, toggle, rememberHost, minimizeTo }
}
