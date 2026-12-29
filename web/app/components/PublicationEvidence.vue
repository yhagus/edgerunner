<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
const props = defineProps<{ runId?: string; finding?: QaFinding }>()
const selection = defineModel<Schemas['ScreenshotSelection']>({ required: true })
const previews = defineModel<Record<string, string>>('previews', { required: true })
const recordings = defineModel<Record<string, string>>('recordings', { required: true })
const videos = ref<{ id: string; name: string; available?: boolean }[]>([])
async function toggleVideo(id: string) {
  selection.value.confirmed = false
  if (selection.value.videos.includes(id)) {
    selection.value.videos = selection.value.videos.filter((value) => value !== id)
    selection.value.reviewedVideos = selection.value.reviewedVideos.filter((value) => value !== id)
    delete recordings.value[id]
    return
  }
  try {
    recordings.value[id] = (await link(id)).url
    selection.value.videos.push(id)
  } catch {
    error.value = 'The recording is unavailable.'
  }
}
function watched(id: string, event: Event) {
  const video = event.currentTarget as HTMLVideoElement
  const played = video.played
  if (played.length === 1 && played.start(0) < 0.25 && played.end(0) >= video.duration - 0.25) {
    selection.value.reviewedVideos = selection.value.videos.filter(
      (value) => value === id || selection.value.reviewedVideos.includes(value),
    )
  }
}
const project = useProject()
const { listArtifacts } = useTestRuns()
const link = useArtifactLinks()
const available = ref<{ id: string; name: string; available?: boolean }[]>([])
const error = ref('')
onMounted(async () => {
  if (!project.value.sharingSettings.allowEvidence) return
  try {
    const files = props.finding?.artifacts ?? (props.runId ? await listArtifacts(props.runId) : [])
    videos.value = files.filter((a) => a.kind === 'video')
    for (const id of selection.value.videos) {
      if (videos.value.some((a) => a.id === id && a.available !== false))
        recordings.value[id] = (await link(id)).url
    }
    available.value = files.filter((a) => a.kind === 'screenshot')
    for (const item of selection.value.images ?? []) {
      if (
        item.id &&
        !previews.value[item.id] &&
        available.value.some((f) => f.id === item.id && f.available !== false)
      )
        await render(item.id, item.masks)
    }
  } catch {
    error.value = 'The screenshots could not be loaded.'
  }
})
const loading = ref(false)
async function render(id: string, masks: Schemas['ScreenshotMask'][] = []) {
  const original = new Image()
  original.crossOrigin = 'anonymous'
  original.src = (await link(id)).url
  await original.decode()
  const canvas = document.createElement('canvas')
  canvas.width = original.naturalWidth
  canvas.height = original.naturalHeight
  const context = canvas.getContext('2d')
  if (!context) throw new Error('Canvas unavailable')
  context.drawImage(original, 0, 0)
  for (const mask of masks)
    context.fillRect(mask.x ?? 0, mask.y ?? 0, mask.width ?? 0, mask.height ?? 0)
  previews.value[id] = canvas.toDataURL()
}
const missing = computed(
  () => selection.value.images?.filter((i) => i.id && !previews.value[i.id]) ?? [],
)
async function toggle(id: string) {
  const images = selection.value.images ?? []
  if (images.some((i) => i.id === id)) {
    delete previews.value[id]
    selection.value = {
      ...selection.value,
      images: images.filter((i) => i.id !== id),
      confirmed: false,
    }
    return
  }
  loading.value = true
  try {
    await render(id)
    selection.value = {
      ...selection.value,
      images: [...images, { id, masks: [] }],
      confirmed: false,
    }
    error.value = ''
  } catch {
    error.value = 'This screenshot is unavailable.'
  } finally {
    loading.value = false
  }
}
let start: { x: number; y: number } | undefined
function point(e: PointerEvent) {
  const img = e.currentTarget as HTMLImageElement
  const r = img.getBoundingClientRect()
  return {
    x: Math.max(0, Math.min(img.naturalWidth, ((e.clientX - r.left) * img.naturalWidth) / r.width)),
    y: Math.max(
      0,
      Math.min(img.naturalHeight, ((e.clientY - r.top) * img.naturalHeight) / r.height),
    ),
  }
}
function begin(e: PointerEvent) {
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  start = point(e)
}
function redactRegion(id: string, e: PointerEvent) {
  if (!start) return
  const end = point(e)
  const x = Math.floor(Math.min(start.x, end.x)),
    y = Math.floor(Math.min(start.y, end.y))
  const width = Math.ceil(Math.max(start.x, end.x)) - x,
    height = Math.ceil(Math.max(start.y, end.y)) - y
  start = undefined
  const img = e.currentTarget as HTMLImageElement
  const item = selection.value.images?.find((i) => i.id === id)
  if (!item || !width || !height) return
  const canvas = document.createElement('canvas')
  canvas.width = img.naturalWidth
  canvas.height = img.naturalHeight
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('Canvas unavailable')
  ctx.drawImage(img, 0, 0)
  ctx.fillRect(x, y, width, height)
  previews.value[id] = canvas.toDataURL()
  item.masks = [...(item.masks ?? []), { x, y, width, height }]
  selection.value.confirmed = false
}
</script>
<template>
  <div class="space-y-3">
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="finding?.artifacts.some((a) => !a.available)">
      Some Test Artifacts have expired and are unavailable.
    </p>
    <button
      v-for="item in missing"
      :key="item.id"
      type="button"
      @click="item.id && toggle(item.id)"
    >
      Remove unavailable screenshot
    </button>
    <p v-if="!available.length">No screenshots available for sharing.</p>
    <div v-for="file in available" :key="file.id">
      <label
        ><input
          type="checkbox"
          :disabled="loading || file.available === false"
          :checked="!!previews[file.id]"
          @change="toggle(file.id)"
        />
        {{ file.name }} {{ file.available === false ? '(unavailable)' : '' }}</label
      >
      <template v-if="previews[file.id]">
        <p>Drag over sensitive areas to black them out. Deselect to reset.</p>
        <img
          class="w-full touch-none cursor-crosshair"
          draggable="false"
          :src="previews[file.id]"
          alt="Screenshot for redaction"
          @pointerdown="begin"
          @pointerup="redactRegion(file.id, $event)"
          @pointercancel="start = undefined"
        />
      </template>
    </div>
    <div v-for="video in videos" :key="video.id">
      <label
        ><input
          type="checkbox"
          :checked="selection.videos.includes(video.id)"
          :disabled="video.available === false"
          @change="toggleVideo(video.id)"
        />
        {{ video.name }}</label
      >
      <template v-if="recordings[video.id]">
        <video
          controls
          :src="recordings[video.id]"
          class="w-full"
          @ended="watched(video.id, $event)"
        />
        <p v-if="!selection.reviewedVideos.includes(video.id)">
          Watch the full recording before confirming.
        </p>
      </template>
    </div>
    <template v-for="id in selection.videos" :key="id">
      <button v-if="!recordings[id]" type="button" @click="toggleVideo(id)">
        Remove unavailable recording
      </button>
    </template>
    <label class="block" v-if="selection.videos.length && project.sharingSettings.allowDownloads"
      ><input type="checkbox" v-model="selection.videoDownloads" /> Allow video downloads</label
    >
    <template v-if="selection.images.length || selection.videos.length">
      <label class="block" v-if="selection.images.length && project.sharingSettings.allowDownloads"
        ><input type="checkbox" v-model="selection.downloads" /> Allow screenshot downloads</label
      >
      <label class="block"
        ><input
          type="checkbox"
          v-model="selection.confirmed"
          :disabled="
            missing.length > 0 || selection.videos.length !== selection.reviewedVideos.length
          "
        />
        I reviewed all selected evidence for credentials, confidential information and unintended
        personal data and found none.</label
      >
    </template>
  </div>
</template>
