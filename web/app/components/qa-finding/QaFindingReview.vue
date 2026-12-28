<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** Says that a QA Finding is a draft, and lets a user accept or dismiss it. */
const props = defineProps<{
  finding: Pick<QaFinding, 'origin' | 'status'>
  changeStatus: (status: QaFindingStatus) => Promise<void>
}>()

const { can } = useProjectPermissions()

const changingTo = ref<QaFindingStatus>()
const failure = ref<string>()

const text = computed(() =>
  isAgentDraft(props.finding)
    ? {
        title: 'The agent drafted this, and nobody has reviewed it yet',
        description: 'Check the steps and the code before you rely on it.',
      }
    : { title: 'This is a draft', description: 'Open it when it is ready for the developers.' },
)

async function review(status: QaFindingStatus) {
  changingTo.value = status
  failure.value = undefined
  try {
    await props.changeStatus(status)
  } catch (error) {
    failure.value = describeError(error)
  } finally {
    changingTo.value = undefined
  }
}
</script>

<template>
  <UAlert
    role="region"
    aria-label="Review of the draft"
    color="info"
    variant="subtle"
    :icon="isAgentDraft(finding) ? 'i-lucide-bot' : 'i-lucide-pencil-line'"
    :title="text.title"
    :ui="{ title: 'text-highlighted', description: 'text-default' }"
  >
    <template #description>
      <p>{{ text.description }}</p>
      <div v-if="can('qa_findings:update')" class="mt-3 flex flex-wrap gap-2">
        <UButton
          label="Accept as open"
          icon="i-lucide-check"
          :loading="changingTo === 'open'"
          :disabled="Boolean(changingTo)"
          @click="review('open')"
        />
        <UButton
          label="Dismiss"
          icon="i-lucide-ban"
          color="neutral"
          variant="outline"
          :loading="changingTo === 'dismissed'"
          :disabled="Boolean(changingTo)"
          @click="review('dismissed')"
        />
      </div>
      <p v-if="failure" role="alert" class="mt-2 text-error">{{ failure }}</p>
    </template>
  </UAlert>
</template>
