<script setup lang="ts">
import type { Schemas } from '~/api/api-client'

defineProps<{ roles: Schemas['UserViewRole'][] }>()
</script>

<template>
  <div class="flex flex-wrap gap-1">
    <UBadge
      v-for="role in roles"
      :key="role.id"
      :label="roleLabel(role.name)"
      color="neutral"
      variant="subtle"
    />
    <span v-if="roles.length === 0" class="text-muted">No role</span>
  </div>
</template>
