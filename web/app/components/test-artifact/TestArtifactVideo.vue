<script setup lang="ts">
/** Plays a video. Goes on at the same place when its link expires in between. */
const props = defineProps<{ artifact: TestArtifact }>()

const { url, isExpired, error, renew } = useArtifactLink(props.artifact.id)

const video = useTemplateRef('video')
const cannotPlay = ref(false)
let resumeAt: { time: number; isPaused: boolean } | undefined

async function handleError() {
  if (!video.value) return
  // With a new link that does not play either, the link was not the reason.
  if (!isExpired.value || resumeAt) {
    cannotPlay.value = true
    return
  }
  resumeAt = { time: video.value.currentTime, isPaused: video.value.paused }
  await renew()
}

function handleLoaded() {
  if (!video.value || !resumeAt) return
  const { time, isPaused } = resumeAt
  resumeAt = undefined
  video.value.currentTime = time
  // The browser may insist on a click, and then the button to play is there.
  if (!isPaused) void video.value.play().catch(() => undefined)
}

function handleRetry() {
  cannotPlay.value = false
  resumeAt = undefined
  void renew()
}
</script>

<template>
  <TestArtifactProblem v-if="error" :error="error" @retry="renew()" />
  <UEmpty
    v-else-if="cannotPlay"
    role="alert"
    variant="naked"
    icon="i-lucide-video-off"
    title="This video does not play"
    description="It may be damaged, or this browser cannot play its format. Download it to watch it in another player."
    :actions="[{ label: 'Try again', color: 'neutral', variant: 'outline', onClick: handleRetry }]"
  />
  <div v-else class="flex min-h-0 flex-1 items-center justify-center bg-elevated/50 p-3">
    <video
      v-if="url"
      ref="video"
      :src="url"
      controls
      preload="metadata"
      :aria-label="artifact.name"
      class="max-h-full max-w-full"
      @error="handleError"
      @loadedmetadata="handleLoaded"
    />
  </div>
</template>
