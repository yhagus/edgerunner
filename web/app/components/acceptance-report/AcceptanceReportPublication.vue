<script setup lang="ts">
/** Whether this view of a draft can be published, and what still keeps it from that. */
const props = defineProps<{ publication: AcceptanceReport['publication']; language: string }>()

const pending = computed(() => props.publication.pendingTranslationIds.length)
const name = computed(() => reportLanguageLabel(props.language))
</script>

<template>
  <div role="status" aria-label="Publication readiness" class="space-y-2">
    <UAlert
      v-if="!publication.ready"
      color="warning"
      variant="subtle"
      icon="i-lucide-triangle-alert"
      :title="`Not ready for publication in ${name}`"
      :description="`Machine translations awaiting human review: ${pending}.`"
    />
    <p v-else class="text-sm text-muted">No translation in {{ name }} awaits review.</p>
    <p v-if="publication.untranslated > 0" class="text-sm text-warning">
      Texts without a translation, shown as originally written: {{ publication.untranslated }}.
    </p>
  </div>
</template>
