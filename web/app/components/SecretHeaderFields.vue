<script setup lang="ts">
/** Edits HTTP headers whose values are secrets. */
const headers = defineModel<EditableHeader[]>({ required: true })

function handleAdd() {
  headers.value.push({ key: crypto.randomUUID(), name: '', value: '' })
}
</script>

<template>
  <div class="space-y-3">
    <div v-for="(header, index) in headers" :key="header.key" class="flex items-start gap-2">
      <div class="grid flex-1 gap-2 sm:grid-cols-[2fr_3fr]">
        <UFormField :name="`headers.${index}.name`">
          <UInput
            v-model="header.name"
            :aria-label="`Name of header ${index + 1}`"
            placeholder="Authorization"
            autocomplete="off"
            spellcheck="false"
            class="w-full"
          />
        </UFormField>
        <UFormField :name="`headers.${index}.value`">
          <UInput
            v-model="header.value"
            type="password"
            :aria-label="`Value of header ${index + 1}`"
            placeholder="Value"
            autocomplete="new-password"
            class="w-full"
          />
        </UFormField>
      </div>
      <UButton
        icon="i-lucide-trash-2"
        color="neutral"
        variant="ghost"
        :aria-label="`Remove header ${index + 1}`"
        @click="headers.splice(index, 1)"
      />
    </div>
    <UButton
      label="Add header"
      icon="i-lucide-plus"
      color="neutral"
      variant="outline"
      :disabled="headers.length >= maxSecretHeaders"
      @click="handleAdd"
    />
  </div>
</template>
