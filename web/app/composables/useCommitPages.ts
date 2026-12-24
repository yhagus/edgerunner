interface CommitPage<Commit> {
  items: Commit[]
  /** Empty on the last page. */
  nextPageToken: string
}

/** Adds older pages of a history to its first one. */
export function useCommitPages<Commit>(
  firstPage: Readonly<Ref<CommitPage<Commit> | undefined>>,
  loadPage: (pageToken: string) => Promise<CommitPage<Commit>>,
) {
  const toast = useToast()

  const olderPages = shallowRef<CommitPage<Commit>[]>([])
  const pages = computed(() => (firstPage.value ? [firstPage.value, ...olderPages.value] : []))
  const commits = computed(() => pages.value.flatMap(({ items }) => items))
  const nextPageToken = computed(() => pages.value.at(-1)?.nextPageToken)

  async function loadOlder() {
    if (!nextPageToken.value) return
    try {
      const page = await loadPage(nextPageToken.value)
      olderPages.value = [...olderPages.value, page]
    } catch {
      toast.add({ title: 'The older commits could not load. Try again.', color: 'error' })
    }
  }

  return { commits, nextPageToken, loadOlder }
}
