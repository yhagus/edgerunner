<script setup lang="ts">
/** Checks the agent suggested beyond the agreement. They are not part of the scope. */
defineProps<{
  reviewId: string
  risks: Pick<AcceptanceRisk, 'id' | 'description' | 'reason'>[]
  mayDecide: boolean
  isSaving: boolean
}>()
const emit = defineEmits<{ dismiss: [id: string] }>()

const { can } = useProjectPermissions()
const projectId = useProject().value.id
const headingId = useId()
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-2">
    <h3 :id="headingId" class="font-medium text-highlighted">Outside the Agreed Scope</h3>
    <p v-if="risks.length === 0" class="text-sm text-muted">No risks were suggested to you.</p>
    <ul v-else class="divide-y divide-default rounded-md border border-default">
      <li v-for="risk in risks" :key="risk.id" class="flex flex-wrap items-start gap-3 p-3">
        <div class="min-w-0 flex-1 wrap-anywhere">
          <p class="whitespace-pre-wrap">{{ risk.description }}</p>
          <p v-if="risk.reason" class="text-sm whitespace-pre-wrap text-muted">{{ risk.reason }}</p>
        </div>
        <UButton
          v-if="mayDecide"
          label="Dismiss"
          size="sm"
          color="neutral"
          variant="outline"
          :disabled="isSaving"
          @click="emit('dismiss', risk.id)"
        />
      </li>
    </ul>
    <UButton
      v-if="risks.length > 0 && can('user_acceptance:create')"
      :to="`${reviewLink(projectId, reviewId)}/changes/new`"
      label="Propose a Scope Change"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />
  </section>
</template>
