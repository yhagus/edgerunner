import { unwrap } from '~/api/api-client'

/** The most that the API lists at once. */
const largestPage = 100

/** Reads what the QA Assets of the open Project test: Scenarios, Test Specs and tags. */
export function useScenarios() {
  const api = useApi()
  const path = { projectId: useProject().value.id }
  const base = '/api/v1/projects/{projectId}'

  /** Reads all Test Specs, because the API does not say which tags those of a Scenario have. */
  async function listTestSpecs(): Promise<IndexedTestSpec[]> {
    const specs: IndexedTestSpec[] = []
    for (let page = 1; ; page += 1) {
      const query = { page, limit: largestPage }
      // Each page says whether there is another one.
      // oxlint-disable-next-line no-await-in-loop
      const answer = await unwrap(api.GET(`${base}/test-specs`, { params: { path, query } }))
      specs.push(...answer.items)
      if (answer.items.length < largestPage) return specs
    }
  }

  return {
    projectId: path.projectId,
    listScenarios: (query: ScenarioFilter & { page: number; limit: number }) =>
      unwrap(api.GET(`${base}/scenarios`, { params: { path, query } })),
    listTestSpecs,
    listTags: () => unwrap(api.GET(`${base}/test-tags`, { params: { path } })),
  }
}
