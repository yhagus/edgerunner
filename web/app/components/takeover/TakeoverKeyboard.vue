<script setup lang="ts">
import { useMediaQuery } from '@vueuse/core'

/** Tells whoever has control of a browser how to type there, and sends it text. */
defineProps<{ isLive: boolean }>()
const emit = defineEmits<{
  focusScreen: []
  pressKeys: [keysyms: readonly number[]]
}>()

/** The keyboard of a phone does not open for the screen, only for the field here. */
const hasTouchScreen = useMediaQuery('(pointer: coarse)')
const isFieldWanted = ref<boolean>()
const isFieldShown = computed(() => isFieldWanted.value ?? hasTouchScreen.value)

const leaveHintId = useId()
const text = ref('')

function handleSend() {
  emit('pressKeys', keysymsOf(text.value))
  text.value = ''
}
</script>

<template>
  <div class="space-y-2">
    <div class="flex flex-wrap items-center gap-1">
      <UButton
        label="Type in the browser"
        icon="i-lucide-keyboard"
        color="neutral"
        variant="outline"
        :disabled="!isLive"
        :aria-describedby="leaveHintId"
        @click="emit('focusScreen')"
      />
      <UButton
        label="Send text"
        icon="i-lucide-clipboard-type"
        color="neutral"
        variant="ghost"
        :aria-expanded="isFieldShown"
        @click="isFieldWanted = !isFieldShown"
      />
      <p :id="leaveHintId" class="ms-1 text-xs text-muted" :class="{ hidden: hasTouchScreen }">
        All keys go to the browser then, also Tab and Escape.
        <span class="whitespace-nowrap"
          ><UKbd v-for="key in leaveScreenKeys" :key="key" class="me-0.5">{{ key }}</UKbd> leaves
          it.</span
        >
      </p>
    </div>
    <form v-if="isFieldShown" class="flex flex-wrap gap-1" @submit.prevent="handleSend">
      <UInput
        v-model="text"
        aria-label="Text to type in the browser"
        placeholder="Text to type where the cursor is"
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        class="min-w-48 flex-1"
      />
      <UButton type="submit" label="Send" :disabled="!isLive || !text" />
      <UButton
        v-for="(keysym, name) in specialKeys"
        :key="name"
        :label="name"
        color="neutral"
        variant="outline"
        :aria-label="`Press ${name} in the browser`"
        :disabled="!isLive"
        @click="emit('pressKeys', [keysym])"
      />
    </form>
    <p class="text-xs text-muted">
      What you type is removed from the results, ordinary words too. Screenshots and videos still
      show what the page shows. Copy, paste and file dialogs do not work in the browser.
    </p>
  </div>
</template>
