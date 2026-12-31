<script setup lang="ts">
import { useActiveElement, useElementBounding, useMediaQuery } from '@vueuse/core'

const wide = useMediaQuery('(min-width: 56rem)')
const form = useTemplateRef('form')
const active = useActiveElement()
const field = computed(() => (active.value instanceof HTMLInputElement ? active.value : null))
const { top: fieldTop, height, update } = useElementBounding(field)
const { top, height: formHeight } = useElementBounding(form)
watch(formHeight, () => update())
const marker = ref(0)

watchEffect(() => {
  if (field.value && height.value) marker.value = fieldTop.value - top.value + height.value / 2
})
</script>

<template>
  <main class="auth">
    <section class="entry">
      <div ref="form" class="auth-form">
        <AppLogo class="brand" />
        <UIcon
          v-if="wide && marker"
          name="i-lucide-move-right"
          aria-hidden="true"
          class="pointer"
          :class="{ visible: field && marker }"
          :style="{ transform: 'translateY(' + marker + 'px)' }"
        />
        <slot />
      </div>
    </section>
    <LazyAuthTrack v-if="wide" />
  </main>
</template>

<style scoped>
.auth {
  --ui-primary: #5623cc;
  --ui-text-highlighted: #161036;
  --ui-text-muted: #625b78;
  --ui-text: #43365f;
  --ui-border-accented: #938da8;
  --ui-bg: white;
  display: grid;
  min-height: 100svh;
  background: var(--ui-bg);
  color: var(--ui-text-highlighted);
  caret-color: var(--ui-primary);
}

.dark .auth {
  --ui-primary: #bba2ff;
  --ui-text-highlighted: #f8f5ff;
  --ui-text: #e1dafa;
  --ui-text-muted: #c7bddf;
  --ui-border-accented: #766b8d;
  --ui-bg: #18142a;
}

@media (min-width: 56rem) {
  .auth {
    grid-template-columns: 45.8333% 1fr;
  }
}

.entry {
  display: grid;
  place-items: center;
  padding: clamp(2rem, 6svh, 4rem) clamp(1.5rem, 5vw, 4rem);
}

.auth-form {
  position: relative;
  width: min(100%, 24.25rem);
  min-width: 0;
  overflow-wrap: anywhere;
}

.brand {
  gap: 0.625rem;
  font-size: 1.5rem;
  font-weight: 700;
  margin-bottom: clamp(1.75rem, 5.33svh, 3rem);
}

.brand :deep(img) {
  width: 2.25rem;
  height: 2.25rem;
}

.pointer {
  position: absolute;
  top: -0.75rem;
  left: -2.5rem;
  font-size: 1.5rem;
  color: var(--ui-primary);
  opacity: 0;
  pointer-events: none;
}

.pointer.visible {
  opacity: 1;
}
@media (prefers-reduced-motion: no-preference) {
  .pointer {
    transition:
      transform 0.35s cubic-bezier(0.16, 1, 0.3, 1),
      opacity 0.16s;
  }
}

.auth-form :deep(::selection) {
  background: #dacaff;
  color: #161036;
}

.auth-form :deep(h1) {
  font-size: clamp(2rem, 3.2vw, 2.75rem);
  font-weight: 700;
  line-height: 1.12;
  letter-spacing: -0.038em;
  text-wrap: balance;
  margin-bottom: 1.25rem;
}

.auth-form :deep(h1 + form) {
  margin-top: clamp(1.5rem, 4svh, 2.375rem);
}
.auth-form :deep(form) {
  display: grid;
  gap: 1.5rem;
}
.auth-form :deep(label) {
  font-size: 1rem;
  font-weight: 560;
}
.auth-form :deep(input) {
  font-size: 1rem;
  height: 3.375rem;
  padding-inline-start: 0.94rem;
  margin-top: 0.25rem;
  border-radius: 0.6875rem;
  --tw-ring-color: var(--ui-border-accented);
}

.auth-form :deep(input[aria-invalid='true']) {
  --tw-ring-color: var(--ui-error);
}
.auth-form :deep(input:focus-visible) {
  --tw-ring-color: var(--ui-primary);
}
.auth-form :deep(a) {
  color: var(--ui-primary);
  font-weight: 560;
  text-underline-offset: 0.22em;
}
.auth-form :deep(a:hover) {
  text-decoration: underline;
}
.auth-form :deep(a:focus-visible) {
  outline: 2px solid currentColor;
  outline-offset: 3px;
}
.auth-form :deep(.action) {
  width: 100%;
  justify-content: center;
  font-size: 1.0625rem;
  font-weight: 600;
  min-height: 3.375rem;
  border-radius: 0.6875rem;
  background: #5623cc;
  color: white;
  cursor: pointer;
  margin-top: 0.375rem;
}
.auth-form :deep(.action:hover) {
  background: #4115aa;
}
.auth-form :deep(.action:disabled) {
  cursor: wait;
}
.auth-form :deep(.alternate) {
  text-align: center;
  color: var(--ui-text-muted);
  margin-top: 1.625rem;
}
@media (max-height: 750px) {
  .brand {
    margin-bottom: 1.5rem;
  }
  .auth-form :deep(form) {
    gap: 1rem;
  }
}
</style>
