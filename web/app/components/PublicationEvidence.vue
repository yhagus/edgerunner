<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
const props = defineProps<{ runId?: string; finding?: QaFinding }>()
const selection = defineModel<Schemas['ScreenshotSelection']>({ required: true })
const previews = defineModel<Record<string, string>>('previews', { required: true })
const project = useProject()
const { listArtifacts } = useTestRuns()
const link = useArtifactLinks()
const available = ref<{ id: string; name: string; available?: boolean }[]>([])
const error = ref('')
onMounted(async () => {
  if (!project.value.sharingSettings.allowEvidence) return
  try {
    const files = props.finding?.artifacts ?? (props.runId ? await listArtifacts(props.runId) : [])
    available.value = files.filter((a) => a.kind === 'screenshot')
  } catch {
    error.value = 'The screenshots could not be loaded.'
  }
})
const loading = ref(false)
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
    previews.value[id] = canvas.toDataURL()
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
function mask(id: string, e: PointerEvent) {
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
          @pointerup="mask(file.id, $event)"
          @pointercancel="start = undefined"
        />
      </template>
    </div>
    <template v-if="selection.images?.length">
      <label class="block" v-if="project.sharingSettings.allowDownloads"
        ><input type="checkbox" v-model="selection.downloads" /> Allow screenshot downloads</label
      >
      <label class="block"
        ><input type="checkbox" v-model="selection.confirmed" /> I reviewed all selected screenshots
        for credentials, confidential information and unintended personal data and found
        none.</label
      >
    </template>
  </div>
</template>
