<script setup lang="ts">
/** How many requirements stopped working, came back or keep failing, and which. */
const props = defineProps<{ stability: ReportContent['stability']; language: string }>()

const words = computed(() => reportWords(props.language))
const counts = computed(() =>
  (['outstanding', 'restored', 'recurring', 'affectedEssential'] as const).map((key) => ({
    label: words.value.text[key],
    requirements: props.stability[key],
  })),
)
</script>

<template>
  <section :aria-label="words.text.stabilityTitle" class="space-y-3">
    <h3 class="font-semibold text-highlighted">{{ words.text.stabilityTitle }}</h3>
    <dl class="grid gap-3 sm:grid-cols-2">
      <div v-for="count in counts" :key="count.label" class="rounded-md bg-elevated/50 p-3">
        <dt class="text-sm text-muted">{{ count.label }}</dt>
        <dd>
          <span class="text-xl font-semibold text-highlighted">{{
            count.requirements.length
          }}</span>
          <span
            v-for="requirement in count.requirements"
            :key="requirement.requirementId"
            class="block text-sm wrap-anywhere"
          >
            {{ requirement.reference }} {{ requirement.title }}
          </span>
        </dd>
      </div>
    </dl>
  </section>
</template>
