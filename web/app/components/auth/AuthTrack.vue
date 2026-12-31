<script setup lang="ts">
import { useDocumentVisibility, usePreferredReducedMotion, useResizeObserver } from '@vueuse/core'
import { OrthographicCamera, WebGLRenderer, MathUtils } from 'three'
import { createTrackModel, stations } from './trackModel'

const steps = [
  {
    name: 'Write',
    icon: 'i-lucide-code-xml',
    copy: 'Ask the AI agent to turn a scenario into a Playwright test you can edit.',
  },
  {
    name: 'Run',
    icon: 'i-lucide-play',
    copy: 'Run browser and API tests on demand or schedule them for later.',
  },
  {
    name: 'Trace',
    icon: 'i-lucide-search',
    copy: 'Follow a failed step through its trace and screenshots to the source code.',
  },
]

const controls = useTemplateRef('controls')
const canvas = useTemplateRef('canvas')
const stage = useTemplateRef('stage')
const visible = useDocumentVisibility()
const reduced = usePreferredReducedMotion()
const paused = ref(false)
const moving = computed(() => !paused.value && reduced.value !== 'reduce')
const ready = ref(false)
const selected = ref<number>()
const hovered = ref<number>()
const caption = computed(() => (selected.value === undefined ? undefined : steps[selected.value]))

let renderer: WebGLRenderer | undefined
let model: ReturnType<typeof createTrackModel> | undefined
const camera = new OrthographicCamera(-390, 390, 355, -355, 1, 3000)
camera.position.set(0, 900, 1200)
camera.lookAt(0, 0, 0)
let time = 0
let launch = -10
let lapStart = -10
let direction = 1
let pressed = -10
let lastFrame = 0
let frame = 0
const target = { x: 0, y: 0 }
const tilt = { x: 0, y: 0 }

function resize() {
  if (!stage.value || !renderer || !model) return
  const { clientWidth: width, clientHeight: height } = stage.value
  if (!width || !height) return
  const scale = Math.min(width / 780, height / 710)
  renderer.setSize(width, height, false)
  camera.left = -width / (2 * scale)
  camera.right = -camera.left
  camera.top = height / (2 * scale)
  camera.bottom = -camera.top
  camera.updateProjectionMatrix()
  model.setViewWidth(camera.right)
  draw(0)
}

function draw(dt: number) {
  if (!model || !renderer || !stage.value) return
  time += dt
  const flight = Math.max(0, 1 - (time - launch) / 0.78)
  const jump = 480 * flight * (1 - flight)
  const progress = (time - lapStart) / 4
  const lap = direction * MathUtils.smoothstep(progress, 0, 1)
  const ball = model.moveBall(31 * Math.sin(time * 0.94) + jump * 0.52, lap, jump)
  model.hubs.forEach((hub, index) => {
    const lift = hovered.value === index ? 10 : 0
    const press = selected.value === index ? 17 * Math.max(0, 1 - (time - pressed) / 0.24) : 0
    const offset = MathUtils.damp(hub.offset, lift - press, 24, dt)
    hub.press(offset)
    const button = controls.value?.[index]
    if (!button) return
    const dx = ball.x - hub.base.position.x
    const dy = (ball.z - hub.base.position.z) * 0.6 - (ball.y - 46) * 0.8
    button.style.setProperty('--ink', String(MathUtils.smoothstep(Math.hypot(dx, dy), 70, 115)))
    button.style.translate = '0 ' + -offset * 0.625 + '%'
  })
  for (const axis of ['x', 'y'] as const) {
    tilt[axis] = MathUtils.damp(tilt[axis], target[axis], 5, dt)
    stage.value.style.setProperty('--' + axis, String(tilt[axis]))
  }
  renderer.render(model.scene, camera)
}

function tick(now: number) {
  frame = requestAnimationFrame(tick)
  const elapsed = now - lastFrame
  if (elapsed < 1000 / 30 - 1 && time - lapStart > 4 && time - launch > 1 && time - pressed > 1)
    return
  lastFrame = now
  draw(Math.min(elapsed / 1000, 0.1))
}

function follow(event: PointerEvent) {
  if (!moving.value || !stage.value) return
  const rect = stage.value.getBoundingClientRect()
  target.x = (2 * (event.clientX - rect.left)) / rect.width - 1
  target.y = (2 * (event.clientY - rect.top)) / rect.height - 1
}

function activate(index?: number) {
  selected.value = index === selected.value ? undefined : index
  if (!moving.value) return
  pressed = time
  if (index === 0 || time - lapStart < 4) launch = time
  else {
    direction = index === 2 ? -1 : 1
    lapStart = time
  }
}

function updateLoop() {
  cancelAnimationFrame(frame)
  if (ready.value && !moving.value) {
    // Park in view even when the user pauses midway through a lap.
    launch = lapStart = pressed = -10
    draw(0)
  }
  if (ready.value && moving.value && visible.value === 'visible') {
    lastFrame = performance.now()
    frame = requestAnimationFrame(tick)
  }
}

watch([moving, visible, ready], updateLoop)
useResizeObserver(stage, resize)
onMounted(() => {
  if (!canvas.value) return
  const context = canvas.value.getContext('webgl2', { alpha: true, antialias: true })
  if (!context) return
  try {
    renderer = new WebGLRenderer({ canvas: canvas.value, context, alpha: true, antialias: true })
    renderer.setPixelRatio(MathUtils.clamp(window.devicePixelRatio, 1.5, 2))
    model = createTrackModel()
    resize()
    ready.value = true
  } catch {
    ready.value = false
  }
})
onUnmounted(() => {
  cancelAnimationFrame(frame)
  model?.dispose()
  renderer?.dispose()
})
</script>

<template>
  <aside class="story" aria-label="How Edgerunner works">
    <div ref="stage" class="stage" @pointermove="follow" @pointerleave="target.x = target.y = 0">
      <div v-if="!ready" class="still" />
      <div class="model" :class="{ ready }">
        <canvas
          ref="canvas"
          aria-hidden="true"
          @click="activate()"
          @webglcontextlost="ready = false"
          @webglcontextrestored="ready = true"
        />
        <div v-if="ready" class="stations">
          <button
            v-for="(point, index) in stations"
            :key="index"
            ref="controls"
            type="button"
            class="station"
            :style="{
              left: (point.x + 390) / 7.8 + '%',
              top: (point.z * 0.6 + 355 - 37) / 7.1 + '%',
            }"
            :aria-label="steps[index]?.name"
            :aria-pressed="selected === index"
            @pointerenter="hovered = index"
            @pointerleave="hovered = undefined"
            @focus="hovered = index"
            @blur="hovered = undefined"
            @click="activate(index)"
          >
            <UIcon :name="steps[index]?.icon" />
          </button>
        </div>
      </div>
    </div>
    <button
      v-if="ready && reduced !== 'reduce'"
      type="button"
      class="motion"
      :aria-label="paused ? 'Resume animation' : 'Pause animation'"
      @click="paused = !paused"
    >
      <UIcon :name="paused ? 'i-lucide-play' : 'i-lucide-pause'" />
    </button>
    <div class="story-copy">
      <h2>Write. Run. Trace.</h2>
      <p aria-live="polite">
        {{
          caption?.copy ??
          'Write Playwright tests with AI, run them on your site, and trace failures back to the source.'
        }}
      </p>
    </div>
  </aside>
</template>

<style scoped>
.story {
  position: sticky;
  top: 0;
  height: 100svh;
  min-height: 30rem;
  background: #e2dafa;
  color: #161036;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.stage {
  flex: 1;
  position: relative;
  container-type: size;
  --x: 0;
  --y: 0;
  background: radial-gradient(
    ellipse at calc(50% + var(--x) * 40%) calc(50% + var(--y) * 35%),
    #f8f4ff99,
    transparent 62%
  );
}

.model,
.still,
canvas {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}

.still {
  mask-image: linear-gradient(black 95%, transparent);
  background: center / min(300cqw, 329.58cqh) auto no-repeat url('/test-track.svg');
}
.model {
  opacity: 0;
  mask-image: linear-gradient(black 93%, transparent);
  transform: scale(1.02) translate(calc(var(--x) * -1%), calc(var(--y) * -0.8%));
}
.ready {
  opacity: 1;
}
.ready canvas {
  cursor: pointer;
}

.stations {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  width: min(100cqw, 109.86cqh);
  aspect-ratio: 780 / 710;
  pointer-events: none;
}

.station,
.motion {
  display: grid;
  place-items: center;
  cursor: pointer;
  border-radius: 50%;
  color: #5623cc;
}

.station {
  pointer-events: auto;
  position: absolute;
  width: 16.4%;
  aspect-ratio: 1;
  transform: translate(-50%, -50%) scaleY(0.6);
  font-size: min(8cqw, 8.8cqh);
}

.station span {
  opacity: var(--ink, 1);
  transform: scaleY(1.18);
}
.station:nth-child(2) span {
  font-size: 0.85em;
}
.station[aria-pressed='true'] {
  color: #155dfc;
}
.station:focus-visible,
.motion:focus-visible {
  outline: 3px solid #321577;
  outline-offset: 2px;
}
.motion {
  position: absolute;
  right: 1.5rem;
  top: 1.5rem;
  width: 2.625rem;
  height: 2.625rem;
  font-size: 1.15rem;
  background: #ffffff70;
}
.motion:hover {
  background: #ffffff;
}

.story-copy {
  padding: 0 8.85% clamp(2rem, 6.45svh, 4.5rem);
}
h2 {
  font-size: clamp(2rem, 3.27vw, 4rem);
  line-height: 1.14;
  letter-spacing: -0.038em;
  font-weight: 700;
  margin-bottom: 0.875rem;
}
p {
  font-size: clamp(1rem, 1.39vw, 1.375rem);
  line-height: 1.5;
  max-width: 28em;
  min-height: 3em;
  color: #43366d;
  text-wrap: pretty;
}
</style>
