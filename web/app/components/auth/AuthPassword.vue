<script setup lang="ts">
defineProps<{ current?: boolean; autofocus?: boolean }>()
const password = defineModel<string>({ required: true })
const show = ref(false)
</script>

<template>
  <UFormField
    label="Password"
    name="password"
    :help="current ? undefined : 'At least 8 characters'"
  >
    <UInput
      v-model="password"
      :type="show ? 'text' : 'password'"
      :autocomplete="current ? 'current-password' : 'new-password'"
      :autofocus="autofocus"
      class="w-full"
      size="xl"
    >
      <template #trailing>
        <UButton
          type="button"
          color="neutral"
          variant="ghost"
          size="lg"
          class="cursor-pointer"
          :icon="show ? 'i-lucide-eye-off' : 'i-lucide-eye'"
          :aria-label="show ? 'Hide password' : 'Show password'"
          @click="show = !show"
        />
      </template>
    </UInput>
  </UFormField>
</template>

<style scoped>
:deep(input::-ms-reveal) {
  display: none;
}
</style>
