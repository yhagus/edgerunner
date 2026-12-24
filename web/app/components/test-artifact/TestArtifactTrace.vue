<script setup lang="ts">
import { useEventListener } from '@vueuse/core'

/**
 * Shows a trace in Playwright's viewer, which scripts/copy-trace-viewer.ts
 * puts in place. The viewer needs a service worker, so it shares the origin of
 * the dashboard; its own policy keeps the content of traces from running.
 *
 * It gets the trace as a Blob, not as a link: it reads the file again when the
 * browser restarts its service worker, and by then the link has expired.
 */
const props = defineProps<{ artifact: TestArtifact }>()

const { data, error, refresh } = useArtifactContent(props.artifact.id, (response) =>
  response.blob(),
)

/** Browsers have service workers only on HTTPS and localhost. */
const isSupported = 'serviceWorker' in navigator

const frame = useTemplateRef('frame')
const isViewerReady = ref(false)

useEventListener(window, 'message', ({ source, origin, data: message }: MessageEvent<unknown>) => {
  if (origin !== window.location.origin || source !== frame.value?.contentWindow) return
  if (typeof message === 'object' && message && 'method' in message && message.method === 'ready') {
    isViewerReady.value = true
  }
})

watch([isViewerReady, data], ([isReady, trace]) => {
  if (!isReady || !trace) return
  frame.value?.contentWindow?.postMessage(
    { method: 'load', params: { trace: trace.content } },
    window.location.origin,
  )
})
</script>

<template>
  <UEmpty
    v-if="!isSupported"
    role="alert"
    variant="naked"
    icon="i-lucide-shield-alert"
    title="Traces open only over HTTPS"
    description="The browser allows the trace viewer only on a secure address or on localhost. Download the trace and open it with: npx playwright show-trace"
  />
  <TestArtifactProblem v-else-if="error" :error="error" @retry="refresh()" />
  <template v-else>
    <p v-if="!data" role="status" class="border-b border-default px-3 py-2 text-sm text-muted">
      Downloading the trace, {{ byteSize(artifact.size) }}…
    </p>
    <div class="min-h-0 flex-1 overflow-x-auto">
      <iframe
        ref="frame"
        src="/trace-viewer/index.html"
        title="Playwright trace viewer"
        sandbox="allow-scripts allow-same-origin allow-popups allow-downloads"
        class="h-full w-full min-w-3xl"
      />
    </div>
  </template>
</template>
