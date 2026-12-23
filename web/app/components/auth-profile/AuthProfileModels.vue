<script setup lang="ts">
import type { Schemas } from '~/api/api-client'

defineProps<{ authProfile: Schemas['AuthProfileView'] }>()
</script>

<template>
  <ul class="flex flex-wrap gap-1">
    <li v-for="model in authProfile.allowedModels" :key="model">
      <UBadge
        :label="model === authProfile.defaultModel ? `${model} (default)` : model"
        :color="model === authProfile.defaultModel ? 'primary' : 'neutral'"
        variant="subtle"
        class="break-all"
      />
    </li>
  </ul>
</template>
