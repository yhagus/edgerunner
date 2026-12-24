import { unwrap } from '~/api/api-client'

const groupsPerPage = 20
/** The API's limit for one page. Filters offer the groups with the most tokens. */
const maxFilterChoices = 100

export interface UsageView {
  grouping: UsageGrouping
  period: UsagePeriod
  projectId?: string
  userId?: string
  page: number
}

/**
 * The usage that the query of the page asks for, so that a reload or link
 * restores it, and the Projects and users to filter by.
 */
export function useUsageReport() {
  const api = useApi()
  const route = useRoute()

  const view = computed((): UsageView => {
    const { group, page, project, user } = route.query
    return {
      grouping: isUsageGrouping(group) ? group : 'project',
      period: usagePeriodOf(route.query),
      projectId: textOf(project),
      userId: textOf(user),
      page: Math.max(1, Math.trunc(Number(page)) || 1),
    }
  })

  const loadReport = ({ grouping, page, period, projectId, userId }: UsageView) =>
    unwrap(
      api.GET('/api/v1/usage', {
        params: {
          query: {
            groupBy: grouping,
            ...usageTimeRange(period, new Date()),
            ...(projectId && { projectIds: [projectId] }),
            ...(userId && { userIds: [userId] }),
            page,
            limit: groupsPerPage,
          },
        },
      }),
    )

  const { data, error, status, refresh } = useAsyncData(
    'usage',
    async () => {
      const { grouping } = view.value
      // The names of the groups depend on the grouping, which changes before the answer arrives.
      return { grouping, ...(await loadReport(view.value)) }
    },
    { watch: [view] },
  )

  /** Everybody with usage in the period. The usage also knows those that were deleted. */
  const loadChoices = (groupBy: 'project' | 'user') =>
    unwrap(
      api.GET('/api/v1/usage', {
        params: {
          query: {
            groupBy,
            ...usageTimeRange(view.value.period, new Date()),
            limit: maxFilterChoices,
          },
        },
      }),
    )
  const { data: choices } = useAsyncData(
    'usage-choices',
    async () => {
      const [projects, users] = await Promise.all([loadChoices('project'), loadChoices('user')])
      return { projects: projects.items, users: users.items }
    },
    { default: () => ({ projects: [], users: [] }), watch: [() => view.value.period] },
  )

  return { view, report: data, choices, error, status, refresh, groupsPerPage }
}

function textOf(value: unknown): string | undefined {
  return typeof value === 'string' && value ? value : undefined
}
