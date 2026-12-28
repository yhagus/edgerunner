import { useDocumentVisibility, useIntervalFn } from '@vueuse/core'
import type { InjectionKey } from 'vue'

const projectHistory: InjectionKey<ReturnType<typeof provideChatThreadList>> =
  Symbol('project chat history')

/** Chat and the project sidebar share the same list, pagination and refresh timer. */
export function useChatThreadList() {
  const history = inject(projectHistory)
  if (!history) throw new Error('Chat history is unavailable outside the project workspace')
  return history
}

/** Shows soon enough what the user did on another device, without asking the API all the time. */
const refreshMilliseconds = 30_000

/** The Chat Threads that the user has in the open Project, those with the latest activity first. */
export function provideChatThreadList() {
  const { listThreads, projectId } = useChatThreads()
  const toast = useToast()
  const listLatestThreads = keepLastAnswer(listThreads)

  const {
    data: newestPage,
    error,
    refresh,
  } = useAsyncData(`chat-threads-${projectId}`, () => listLatestThreads(undefined))

  const olderThreads = shallowRef<ChatThread[]>([])
  const olderPageToken = ref<string>()
  /** Empty after the last page. */
  const nextPageToken = computed(() => olderPageToken.value ?? newestPage.value?.nextPageToken)

  const threads = computed(() => {
    if (!newestPage.value) return undefined
    const byId = new Map(olderThreads.value.map((thread) => [thread.id, thread]))
    for (const thread of newestPage.value.items) byId.set(thread.id, thread)
    return [...byId.values()].toSorted((a, b) => b.updatedAt.localeCompare(a.updatedAt))
  })

  async function loadOlder() {
    if (!nextPageToken.value) return
    try {
      const page = await listThreads(nextPageToken.value)
      olderThreads.value = [...olderThreads.value, ...page.items]
      olderPageToken.value = page.nextPageToken
    } catch {
      toast.add({ title: 'The older Chat Threads could not load. Try again.', color: 'error' })
    }
  }

  /** Takes over what is known about a thread, without asking the API. */
  function updateThread(thread: ChatThread) {
    if (!newestPage.value) return
    const others = newestPage.value.items.filter(({ id }) => id !== thread.id)
    newestPage.value = { ...newestPage.value, items: [thread, ...others] }
  }

  function removeThread(id: string) {
    if (!newestPage.value) return
    olderThreads.value = olderThreads.value.filter((thread) => thread.id !== id)
    const items = newestPage.value.items.filter((thread) => thread.id !== id)
    newestPage.value = { ...newestPage.value, items }
  }

  const visibility = useDocumentVisibility()
  useIntervalFn(() => {
    if (visibility.value === 'visible') void refresh()
  }, refreshMilliseconds)

  const history = { threads, nextPageToken, error, refresh, loadOlder, updateThread, removeThread }
  provide(projectHistory, history)
  return history
}
