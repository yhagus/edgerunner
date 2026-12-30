<script setup lang="ts">
/** What a Scope Change does to one requirement: its wording before and after. */
const props = defineProps<{ difference: ScopeDifference }>()

const kinds: Record<string, { label: string; color: 'success' | 'error' | 'info' }> = {
  addition: { label: 'Addition', color: 'success' },
  removal: { label: 'Removal', color: 'error' },
  revision: { label: 'Revision', color: 'info' },
}

const sides = computed(() =>
  [
    { title: 'Before', requirement: props.difference.before },
    { title: 'After', requirement: props.difference.after },
  ].flatMap(({ title, requirement }) => (requirement ? [{ title, requirement }] : [])),
)
const reference = computed(() => sides.value[0]?.requirement.reference)
</script>

<template>
  <li class="space-y-2 rounded-md bg-elevated/50 p-3">
    <p class="flex flex-wrap items-center gap-2 text-sm">
      <UBadge
        :label="kinds[difference.kind]?.label ?? difference.kind"
        :color="kinds[difference.kind]?.color ?? 'neutral'"
        variant="subtle"
      />
      <span class="font-mono wrap-anywhere text-muted">{{ reference }}</span>
    </p>
    <div class="grid gap-3 sm:grid-cols-2">
      <section
        v-for="{ title, requirement } in sides"
        :key="title"
        :aria-label="`${title} ${requirement.reference}`"
        class="min-w-0 space-y-1 text-sm"
      >
        <h5 class="text-muted">{{ title }}</h5>
        <p class="font-medium wrap-anywhere text-highlighted">{{ requirement.title }}</p>
        <BusinessRequirementPriority :priority="requirement.priority" />
        <p v-if="requirement.description" class="wrap-anywhere whitespace-pre-wrap">
          {{ requirement.description }}
        </p>
        <ul class="list-disc space-y-1 pl-5">
          <li
            v-for="(criterion, index) in requirement.criteria"
            :key="index"
            class="wrap-anywhere whitespace-pre-wrap"
          >
            {{ criterion.text }}
            <span v-if="!criterion.mandatory" class="text-muted">(optional)</span>
          </li>
        </ul>
      </section>
    </div>
  </li>
</template>
