import { failureOf, unreachable } from '~/api/api-error'

/** Downloads a Test Artifact into the page. `read` takes what is needed from the answer. */
export function useArtifactContent<Content>(
  artifactId: string,
  read: (response: Response) => Promise<Content>,
) {
  const createLink = useArtifactLinks()

  return useAsyncData(
    `test-artifact-content-${useId()}`,
    async () => {
      const { url } = await createLink(artifactId)
      const response = await fetch(url).catch(() => {
        throw unreachable()
      })
      if (!response.ok) throw await failureOf(response)
      // Shallow: a Blob must not become a reactive object.
      return markRaw({ content: await read(response) })
    },
    { deep: false },
  )
}
