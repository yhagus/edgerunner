<script setup lang="ts">
/** The published addresses of a Target Environment, as links. */
defineProps<{ environment: TargetEnvironment }>()
</script>

<template>
  <dl class="flex flex-wrap gap-x-8 gap-y-2 text-sm">
    <div>
      <dt class="text-xs text-muted">Web base URL</dt>
      <dd>
        <ULink
          :to="environment.webBaseUrl"
          external
          target="_blank"
          class="font-mono text-xs leading-5 wrap-anywhere hover:underline"
        >
          {{ environment.webBaseUrl }}
        </ULink>
      </dd>
    </div>
    <div>
      <dt class="text-xs text-muted">API base URL</dt>
      <dd>
        <ULink
          :to="environment.apiBaseUrl"
          external
          target="_blank"
          class="font-mono text-xs leading-5 wrap-anywhere hover:underline"
        >
          {{ environment.apiBaseUrl }}
        </ULink>
      </dd>
    </div>
  </dl>
</template>
