<script setup lang="ts">
/** The steps to reproduce a defect, in order. */
const steps = defineModel<string[]>({ required: true })

/** The API's limit, see api/project/v1/qa_finding.proto. */
const maxSteps = 50

const fields = useTemplateRef('fields')

async function handleAdd() {
  steps.value = [...steps.value, '']
  await nextTick()
  const inputs = fields.value?.querySelectorAll('textarea')
  inputs?.item(inputs.length - 1).focus()
}

function changeStep(index: number, text: string) {
  steps.value = steps.value.with(index, text)
}

function moveUp(index: number) {
  const [step = ''] = steps.value.slice(index, index + 1)
  steps.value = steps.value.toSpliced(index, 1).toSpliced(index - 1, 0, step)
}

function remove(index: number) {
  steps.value = steps.value.toSpliced(index, 1)
}
</script>

<template>
  <fieldset ref="fields" class="space-y-2">
    <legend class="text-sm font-medium">Steps to reproduce</legend>
    <!-- Steps are plain texts and can be equal, so their place is all that tells them apart. -->
    <div v-for="(step, index) in steps" :key="index" class="flex items-start gap-2">
      <span aria-hidden="true" class="w-5 pt-1.5 text-end text-sm text-muted tabular-nums">
        {{ index + 1 }}.
      </span>
      <UFormField :name="`steps.${index}`" class="min-w-0 flex-1">
        <UTextarea
          :model-value="step"
          :aria-label="`Step ${index + 1}`"
          autoresize
          :rows="1"
          :maxrows="8"
          class="w-full"
          @update:model-value="(text) => changeStep(index, text)"
        />
      </UFormField>
      <UButton
        icon="i-lucide-arrow-up"
        color="neutral"
        variant="ghost"
        :disabled="index === 0"
        :aria-label="`Move step ${index + 1} up`"
        @click="moveUp(index)"
      />
      <UButton
        icon="i-lucide-x"
        color="neutral"
        variant="ghost"
        :aria-label="`Remove step ${index + 1}`"
        @click="remove(index)"
      />
    </div>
    <UFormField name="steps">
      <UButton
        label="Add step"
        icon="i-lucide-plus"
        color="neutral"
        variant="outline"
        :disabled="steps.length >= maxSteps"
        @click="handleAdd"
      />
    </UFormField>
  </fieldset>
</template>
