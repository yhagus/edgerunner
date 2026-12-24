<script setup lang="ts">
import { useResizeObserver } from '@vueuse/core'
import type { ReadingPlace } from '~/utils/reading-place'

/** Scrolls through the turns, and follows the newest one until the user scrolls up. */
const props = defineProps<{
  turns: readonly ChatTurn[]
  hasOlder: boolean
  loadOlder: () => Promise<void>
  /** How the agent's browser is shown, which takes some of the space. */
  browserView: AgentBrowserView
}>()

const nearEndPixels = 48

/** The latest turn that was over already when the user came. */
const latestPastTurn = props.turns.findLast((turn) => !isActiveTurn(turn))?.number ?? 0

const toast = useToast()
const container = useTemplateRef('container')
const followsEnd = ref(true)
let readingPlace: ReadingPlace | undefined
/** The size of the container that both of these belong to. */
let knownSize = ''
let knownScrollTop = 0

function handleScroll() {
  // After a change of size, the observer below has to scroll first.
  if (!container.value || sizeOf(container.value) !== knownSize) return
  const { clientHeight, scrollHeight, scrollTop } = container.value
  knownScrollTop = scrollTop
  followsEnd.value = scrollHeight - scrollTop - clientHeight < nearEndPixels
  readingPlace = readingPlaceIn(container.value)
}

function sizeOf({ clientWidth, clientHeight }: HTMLElement) {
  return `${clientWidth}x${clientHeight}`
}

function scrollToEnd() {
  container.value?.scrollTo({ top: container.value.scrollHeight })
}

/** The event of a scroll comes with the next frame, so a change can be faster. */
function catchUpWithScroll() {
  if (container.value?.scrollTop !== knownScrollTop) handleScroll()
}

function handleResize() {
  if (!container.value) return
  knownSize = sizeOf(container.value)
  if (followsEnd.value) scrollToEnd()
  else if (readingPlace) returnToReadingPlace(container.value, readingPlace)
}

onMounted(scrollToEnd)
useResizeObserver(container, handleResize)
// With the change itself: the observer comes later, when somebody may have scrolled.
watch(() => props.browserView, catchUpWithScroll)
watch(() => props.browserView, handleResize, { flush: 'post' })
// Before the new text is there, so that it does not pull back who just scrolled up.
watch(() => props.turns, catchUpWithScroll)
watch(
  () => props.turns,
  () => followsEnd.value && scrollToEnd(),
  { flush: 'post' },
)
// A user who sends a prompt wants to see it.
watch(
  () => props.turns.at(-1)?.id,
  () => scrollToEnd(),
  { flush: 'post' },
)

async function handleLoadOlder() {
  const heightBefore = container.value?.scrollHeight ?? 0
  followsEnd.value = false
  try {
    await props.loadOlder()
  } catch {
    toast.add({ title: 'The older turns could not load. Try again.', color: 'error' })
    return
  }
  await nextTick()
  // Keeps what the user was reading in place.
  container.value?.scrollBy({ top: container.value.scrollHeight - heightBefore })
}
</script>

<template>
  <div class="relative flex min-h-0 flex-1 flex-col">
    <div
      ref="container"
      tabindex="0"
      role="region"
      aria-label="Conversation"
      class="min-h-0 flex-1 overflow-y-auto rounded-md outline-primary/25 focus-visible:outline-3"
      @scroll.passive="handleScroll"
    >
      <div class="mx-auto max-w-3xl space-y-8 px-1 pb-4">
        <UButton
          v-if="hasOlder"
          label="Load older turns"
          color="neutral"
          variant="outline"
          block
          loading-auto
          @click="handleLoadOlder"
        />
        <UEmpty
          v-if="turns.length === 0"
          variant="naked"
          icon="i-lucide-bot-message-square"
          title="No prompt yet"
          description="The agent reads the Tracked Repositories, explores the Target Environment and writes QA Assets. It never changes product code."
        />
        <ChatTurn
          v-for="turn in turns"
          :key="turn.id"
          :turn="turn"
          :is-watched="turn.number > latestPastTurn"
        />
      </div>
    </div>
    <UButton
      v-if="!followsEnd"
      label="Latest"
      icon="i-lucide-arrow-down"
      color="neutral"
      variant="outline"
      class="absolute bottom-2 left-1/2 -translate-x-1/2 shadow-md"
      @click="scrollToEnd"
    />
  </div>
</template>
