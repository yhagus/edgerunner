<script setup lang="ts">
/** Says whether failures of a Scheduled Run are reported, and how the latest report went. */
const props = defineProps<{ schedule: ScheduledRun }>()

/** The API's limit, see api/project/v1/scheduled_run.proto. */
const maxAttempts = 5

const receiver = computed(() => {
  const { webhook, hasWebhook } = props.schedule
  if (!hasWebhook) return 'None'
  // The API tells its kind only to users who may change it.
  if (!webhook) return 'Failures are reported'
  if (!isWebhookKind(webhook.kind) || webhook.kind === 'generic') return 'Failures go to a service'
  return `Failures go to ${webhookKinds[webhook.kind].label}`
})
const headerNames = computed(() => props.schedule.webhook?.headerNames ?? [])
const delivery = computed(() => props.schedule.webhook?.lastDelivery)

const problem = computed(() => {
  if (!delivery.value?.failureCode) return undefined
  const { failureMessage, responseStatus } = delivery.value
  return responseStatus > 0 ? `HTTP ${responseStatus}: ${failureMessage}` : failureMessage
})
</script>

<template>
  <p>{{ receiver }}</p>
  <p v-if="headerNames.length > 0" class="text-xs wrap-anywhere text-muted">
    <UIcon name="i-lucide-lock" class="align-text-bottom" aria-hidden="true" />
    Headers: {{ headerNames.join(', ') }}
  </p>
  <p v-if="delivery" class="wrap-anywhere">
    <ULink
      v-if="delivery.testRunId"
      :to="testRunLink(schedule.projectId, delivery.testRunId)"
      class="text-highlighted underline hover:no-underline"
      >Latest report</ULink
    >
    <template v-else>Latest report</template>
    <template v-if="delivery.status === 'delivered'">
      delivered
      <NuxtTime
        v-if="delivery.attemptedAt"
        :datetime="delivery.attemptedAt"
        relative
        numeric="auto"
        title
      />
    </template>
    <template v-else-if="delivery.status === 'failed'"> not delivered. {{ problem }} </template>
    <template v-else-if="delivery.attempts === 0">is on its way</template>
    <template v-else>
      not delivered yet, after {{ delivery.attempts }} of {{ maxAttempts }} attempts.
      {{ problem }}
      <template v-if="delivery.nextAttemptAt">
        Next attempt
        <NuxtTime :datetime="delivery.nextAttemptAt" relative numeric="auto" title />
      </template>
    </template>
  </p>
  <!-- Why the time that the report is about has no Test Run. -->
  <p v-if="delivery?.dueMessage" class="text-xs wrap-anywhere text-muted">
    {{ delivery.dueMessage }}
  </p>
</template>
