import { unwrap } from '~/api/api-client'

/** The most that the API lists at once. */
const largestPage = 100

interface Page {
  page: number
  limit: number
}

/** Reads what the QA Assets of the open Project test: Scenarios, Test Specs and tags. */
export function useScenarios() {
  const api = useApi()
  const path = { projectId: useProject().value.id }
  const base = '/api/v1/projects/{projectId}'

  const listTestSpecs = (query: TestSpecFilter & Page) =>
    unwrap(api.GET(`${base}/test-specs`, { params: { path, query } }))

  /** Reads the Test Specs of all pages. */
  async function listAllTestSpecs(filter: TestSpecFilter = {}): Promise<IndexedTestSpec[]> {
    const first = await listTestSpecs({ ...filter, page: 1, limit: largestPage })
    const otherPages = Math.max(0, Math.ceil(first.total / largestPage) - 1)
    const others = await Promise.all(
      Array.from({ length: otherPages }, (_, index) =>
        listTestSpecs({ ...filter, page: index + 2, limit: largestPage }),
      ),
    )
    return [first, ...others].flatMap(({ items }) => items)
  }

  return {
    projectId: path.projectId,
    listScenarios: (query: ScenarioFilter & Page) =>
      unwrap(api.GET(`${base}/scenarios`, { params: { path, query } })),
    listTestSpecs,
    listAllTestSpecs,
    listTags: () => unwrap(api.GET(`${base}/test-tags`, { params: { path } })),
  }
}
