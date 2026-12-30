<script setup lang="ts">
defineProps<{ plan: DeliveryPlan }>()
</script>

<template>
  <div class="space-y-1 rounded-md border border-default p-3 text-sm">
    <p class="text-highlighted">Target date: {{ plan.targetDate || 'none' }}</p>
    <p v-if="plan.checkpoints.length === 0" class="text-muted">No Planned Checkpoints.</p>
    <ul v-else :aria-label="`Planned Checkpoints of version ${plan.version}`">
      <li v-for="checkpoint in plan.checkpoints" :key="checkpoint.date">
        {{ checkpoint.date }}: delivered {{ checkpoint.delivered }}%, verified
        {{ checkpoint.verified }}%, met {{ checkpoint.met }}%
      </li>
    </ul>
    <p class="text-muted">
      Version {{ plan.version }} by {{ plan.recordedBy.name }} on
      <NuxtTime :datetime="plan.recordedAt" date-style="medium" time-style="short" />
    </p>
  </div>
</template>
