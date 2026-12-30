<script setup lang="ts">
/** What the sensitive text checks found in content that is about to leave. */
defineProps<{ issues: { section: string; blocked: boolean }[] }>()
/** Whether the user has reviewed the possible personal information. */
const acknowledged = defineModel<boolean>('acknowledged', { required: true })
</script>

<template>
  <ul v-if="issues.length" aria-label="Sensitive text checks">
    <li v-for="issue in issues" :key="issue.section">
      {{ sensitiveSectionLabel(issue.section) }}:
      {{
        issue.blocked
          ? 'Remove sensitive text before review.'
          : 'Review possible personal information.'
      }}
    </li>
  </ul>
  <label v-if="issues.some((issue) => !issue.blocked)" class="block">
    <input v-model="acknowledged" type="checkbox" />
    I reviewed the possible personal information in this version.
  </label>
</template>
