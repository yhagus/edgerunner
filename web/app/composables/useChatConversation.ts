import type { Schemas } from '~/api/api-client'
import { apiErrorOf, isTemporary } from '~/api/api-error'
import type { ChatTakeoverEvent } from '~/utils/chat-event'

const retryMilliseconds = 3_000

interface AgentBrowserListeners {
  /** The agent may have opened or closed its browser. */
  onBrowserChange: () => void
  /** Control of its browser changed. Undefined when events that tell so may be missing. */
  onTakeover: (event: ChatTakeoverEvent | undefined) => void
}

/**
 * A Chat Thread with its turns, kept up to date by its live events. Every tab
 * and device of the user shows the same, whichever of them sent the turn.
 */
export function useChatConversation(
  threadId: string,
  { onBrowserChange, onTakeover }: AgentBrowserListeners,
) {
  const { cancelTurn, createEventLink, listTurns, readThread, readTurn, renameThread, sendPrompt } =
    useChatThreads()

  const thread = shallowRef<ChatThread>()
  const history = shallowRef(emptyHistory)
  const olderPageToken = ref('')
  const error = shallowRef<unknown>()
  const isDeleted = ref(false)

  const turns = computed(() => history.value.turns)
  const activeTurn = computed(() => {
    const latest = turns.value.at(-1)
    return latest && isActiveTurn(latest) ? latest : undefined
  })

  const { status: streamStatus, start } = useLiveStream({
    createLink: () => createEventLink(threadId),
    eventTypes: chatEventTypes,
    finalEventTypes: finalChatEventTypes,
    onEvent: handleEvent,
    onReset() {
      onTakeover(undefined)
      void load()
    },
  })

  let retryTimer: ReturnType<typeof setTimeout> | undefined
  let isGone = false
  onScopeDispose(() => {
    isGone = true
    clearTimeout(retryTimer)
  })

  function retryLater() {
    clearTimeout(retryTimer)
    if (isGone) return
    retryTimer = setTimeout(() => void load(), retryMilliseconds)
  }

  /** Await the records first: events change the history while a request is under way. */
  function addTurns(records: readonly ChatTurn[]) {
    history.value = mergeTurns(history.value, records)
  }

  /** Loads the thread and its newest turns, at first and after events were missed. */
  const load = coalesce(async () => {
    const isFirstLoad = !thread.value
    try {
      const [threadRecord, page] = await Promise.all([readThread(threadId), listTurns(threadId)])
      thread.value = threadRecord
      addTurns(page.items)
      if (isFirstLoad) olderPageToken.value = page.nextPageToken
      error.value = undefined
    } catch (failure) {
      if (!isFirstLoad && isTemporary(failure)) retryLater()
      else error.value = failure
      return
    }
    onBrowserChange()
    start()
  })

  const loadThread = coalesce(async () => {
    try {
      thread.value = await readThread(threadId)
    } catch {
      return // The next event or a new visit loads it again.
    }
    // A turn that could not be queued is gone without an event of its own.
    if (!thread.value.activeTurn && activeTurn.value) {
      history.value = awaitTurn(history.value, activeTurn.value.id)
      void loadAwaitedTurns()
    }
  })

  const loadAwaitedTurns = coalesce(async () => {
    await Promise.all([...history.value.awaited.keys()].map(loadTurn))
  })

  async function loadTurn(id: string) {
    try {
      addTurns([await readTurn(threadId, id)])
    } catch (failure) {
      if (isTemporary(failure)) retryLater()
      else if (apiErrorOf(failure)?.status === 404) history.value = removeTurn(history.value, id)
    }
  }

  function handleEvent(type: string, data: unknown) {
    const event = chatEventOf(type, data)
    if (!event) return
    if (event.type === 'deleted') isDeleted.value = true
    else if (event.type === 'thread') void loadThread()
    else if (event.type === 'preview') onBrowserChange()
    else if (event.type === 'takeover') onTakeover(event)
    else {
      history.value = applyChatEvent(history.value, event)
      if (!history.value.awaited.has(event.turnId)) return
      void loadAwaitedTurns()
      if (event.type !== 'turn') return
      // Sending a turn can also change the title and the settings.
      void loadThread()
      // No event tells that a browser is gone when its worker crashed.
      onBrowserChange()
    }
  }

  async function loadOlderTurns() {
    const page = await listTurns(threadId, olderPageToken.value)
    addTurns(page.items)
    olderPageToken.value = page.nextPageToken
  }

  async function send(body: Schemas['ChatThreadServiceCreateChatTurnBody']) {
    try {
      addTurns([await sendPrompt(threadId, body)])
    } catch (failure) {
      // Shows the turn that another tab or device was faster with.
      if (apiErrorOf(failure)?.code === 'CHAT_THREAD_BUSY') void load()
      throw failure
    }
    void loadThread()
  }

  async function cancel(turnId: string) {
    addTurns([await cancelTurn(threadId, turnId)])
  }

  async function rename(title: string) {
    thread.value = await renameThread(threadId, title)
  }

  void load()

  return {
    thread: computed(() => thread.value),
    turns,
    activeTurn,
    hasOlderTurns: computed(() => olderPageToken.value !== ''),
    error: computed(() => error.value),
    isDeleted: computed(() => isDeleted.value),
    streamStatus,
    load,
    loadOlderTurns,
    send,
    cancel,
    rename,
  }
}
