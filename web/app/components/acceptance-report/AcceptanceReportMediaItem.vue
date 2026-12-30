<script setup lang="ts">
import { describeError } from '~/api/api-error'

/**
 * A selected screenshot or recording as its recipient would get it, to redact
 * and to confirm.
 */
const props = defineProps<{ reportId: string; media: SelectedReportMedia; busy: boolean }>()
const emit = defineEmits<{ redact: [ScreenshotMask[]]; review: [] }>()

const { readDraftMedia } = useAcceptanceReports()
const { src, error } = useReportMediaSource(
  () => `${props.reportId}-${props.media.id}-${JSON.stringify(props.media.masks)}`,
  () => readDraftMedia(props.reportId, props.media.id),
)
const masks = computed(() =>
  props.media.masks.map(({ x = 0, y = 0, width = 0, height = 0 }) => ({ x, y, width, height })),
)
const isVideo = computed(() => props.media.kind === 'video')
const hasWatched = ref(false)

function handleRedact(mask: ScreenshotMask) {
  emit('redact', [...masks.value, mask])
}

function handleEnded(event: Event) {
  const video = event.currentTarget
  if (video instanceof HTMLVideoElement && hasPlayedThrough(video.played, video.duration)) {
    hasWatched.value = true
  }
}
</script>

<template>
  <div class="space-y-2">
    <p v-if="error" role="alert" class="text-sm text-error">{{ describeError(error) }}</p>
    <p v-else-if="!src" role="status" class="text-sm">Loading the file…</p>
    <video v-else-if="isVideo" controls :src="src" class="w-full" @ended="handleEnded" />
    <template v-else>
      <p class="text-sm text-muted">Drag over sensitive areas to black them out.</p>
      <ScreenshotRedactor :src="src" alt="Screenshot for redaction" @redact="handleRedact" />
    </template>

    <UButton
      v-if="media.masks.length"
      label="Remove redactions"
      color="neutral"
      variant="outline"
      size="xs"
      :disabled="busy"
      @click="emit('redact', [])"
    />
    <p v-if="media.reviewedBy" class="text-sm text-success">
      Reviewed by {{ media.reviewedBy.name }}
    </p>
    <template v-else>
      <p v-if="isVideo && !hasWatched" class="text-sm text-muted">
        Watch the full recording before confirming.
      </p>
      <p class="text-sm">
        Confirm only when it holds no credentials, confidential information or unintended personal
        data.
      </p>
      <UButton
        label="Confirm this file is safe to issue"
        size="sm"
        :disabled="busy || !src || (isVideo && !hasWatched)"
        @click="emit('review')"
      />
    </template>
  </div>
</template>
