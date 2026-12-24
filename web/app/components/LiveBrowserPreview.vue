<script setup lang="ts">
/**
 * The browser of a Test Run, live, from its start to its end. People only
 * watch, unless `interactive` passes on their keys and pointer to whoever holds
 * the controls. The `controls` slot is a row above the screen that stays with it
 * in full size, for who has the controls and how to get them.
 */
const props = withDefaults(
  defineProps<{
    run: Pick<TestRun, 'id' | 'status' | 'preview'>
    title?: string
    interactive?: boolean
  }>(),
  { title: 'Live preview', interactive: false },
)
defineSlots<{
  /** Buttons beside the one for full size. */
  actions?(): unknown
  controls?(props: { isLive: boolean }): unknown
}>()

const { createPreviewLink } = useTestRuns()
const container = useTemplateRef('container')
const { status, start, stop } = useLivePreview({
  createLink: () => createPreviewLink(props.run.id),
  container,
  isInteractive: () => props.interactive,
})

// Before the browser is live, the API would only keep the connection waiting.
const isBrowserLive = computed(() => props.run.preview === 'live')
onMounted(() => isBrowserLive.value && start())
watch(isBrowserLive, (isLive) => (isLive ? start() : stop()))

const phase = computed(() => {
  if (isBrowserLive.value) return status.value
  if (props.run.preview === 'ended') return 'ended'
  return props.run.status === 'queued' ? 'waiting' : 'starting'
})

const messages = {
  waiting: { text: 'Waiting for a runner', icon: 'i-lucide-clock' },
  starting: { text: 'The browser is starting', icon: 'i-lucide-loader-circle' },
  connecting: { text: 'Connecting to the browser', icon: 'i-lucide-loader-circle' },
  reconnecting: {
    text: 'The connection broke. Connecting again…',
    icon: 'i-lucide-loader-circle',
  },
  ended: { text: 'The browser has closed', icon: 'i-lucide-monitor-off' },
  full: {
    text: 'Too many people are watching this browser. Try again when somebody has left.',
    icon: 'i-lucide-users',
  },
  refused: {
    text: 'You can no longer watch this browser. Your access has changed or your Login Session has ended.',
    icon: 'i-lucide-lock',
  },
  failed: { text: 'The live preview does not work right now.', icon: 'i-lucide-circle-alert' },
}
const message = computed(() => (phase.value === 'live' ? undefined : messages[phase.value]))
const canTryAgain = computed(() => phase.value === 'full' || phase.value === 'failed')

const isFullSize = ref(false)
/** Where the screen goes in full size. Moving it there keeps its connection. */
const fullSizeFrame = useTemplateRef('fullSizeFrame')
</script>

<template>
  <section :aria-label="title" class="flex min-w-0 flex-col gap-2">
    <header class="flex items-center gap-2">
      <h3 class="truncate text-sm font-medium text-highlighted">{{ title }}</h3>
      <UBadge v-if="phase === 'live'" label="Live" color="error" variant="subtle" />
      <div class="ml-auto flex items-center gap-1">
        <slot name="actions" />
        <UButton
          icon="i-lucide-maximize-2"
          color="neutral"
          variant="ghost"
          aria-label="Show the browser in full size"
          @click="isFullSize = true"
        />
      </div>
    </header>

    <Teleport :to="fullSizeFrame" :disabled="!fullSizeFrame">
      <div class="flex flex-col gap-2" :class="{ 'h-full': fullSizeFrame }">
        <slot name="controls" :is-live="phase === 'live'" />
        <div
          class="relative overflow-hidden rounded-md border border-default bg-elevated"
          :class="
            fullSizeFrame
              ? 'min-h-0 flex-1'
              : 'aspect-[1280/808] max-h-(--live-preview-max-height,55dvh) w-full'
          "
        >
          <!-- Without pointer events, a touch on the screen scrolls the page and a click cannot focus it. -->
          <div
            ref="container"
            role="img"
            aria-label="Screen of the browser"
            class="absolute inset-0"
            :class="{ 'pointer-events-none': !interactive }"
          />
          <div
            role="status"
            class="absolute inset-0 flex flex-col items-center justify-center gap-2 p-4 text-center text-sm"
            :class="{ 'pointer-events-none': !message }"
          >
            <template v-if="message">
              <UIcon
                :name="message.icon"
                class="size-5 shrink-0 text-muted"
                :class="{ 'motion-safe:animate-spin': message.icon === 'i-lucide-loader-circle' }"
              />
              <p class="max-w-prose">{{ message.text }}</p>
              <UButton
                v-if="canTryAgain"
                label="Try again"
                color="neutral"
                variant="outline"
                @click="start"
              />
            </template>
          </div>
        </div>
      </div>
    </Teleport>

    <p class="flex items-start gap-1.5 text-xs text-muted">
      <UIcon name="i-lucide-eye" class="mt-px size-3.5 shrink-0 text-warning" />
      Passwords and other secrets on the page are visible here.
    </p>

    <UModal
      v-model:open="isFullSize"
      :title="title"
      description="Passwords and other secrets on the page are visible here."
      fullscreen
    >
      <template #body>
        <div ref="fullSizeFrame" class="h-full" />
      </template>
    </UModal>
  </section>
</template>
