<script setup lang="ts">
/** Says in the history what a change is for. */
defineProps<{ placeholder: string }>()
const message = defineModel<string>({ required: true })
</script>

<template>
  <UFormField label="Describe the change" hint="Optional" name="message">
    <UInput
      v-model="message"
      :placeholder="placeholder"
      :maxlength="maxAssetMessageLength"
      autocomplete="off"
      class="w-full"
    />
  </UFormField>
</template>
