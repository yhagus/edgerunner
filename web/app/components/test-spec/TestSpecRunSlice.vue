<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** Starts the launch form with the tests that the list is narrowed down to. */
const props = defineProps<{
  filter: TestSpecFilter
  /** How many Test Specs match. */
  total: number
}>()

const toast = useToast()
const { listAllTestSpecs, projectId } = useScenarios()

const isTooLarge = computed(() => isTooLargeForTestRun(props.filter, props.total))
const opening = ref(false)

async function handleRun() {
  opening.value = true
  try {
    const testSpecs = needsPaths(props.filter) ? await listAllTestSpecs(props.filter) : []
    const paths = testSpecs.map(({ path }) => path)
    await navigateTo(newTestRunLink(projectId, sliceDraft(props.filter, paths)))
  } catch (error) {
    toast.add({
      title: 'The launch form did not open',
      description: describeError(error),
      color: 'error',
    })
  } finally {
    opening.value = false
  }
}
</script>

<template>
  <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
    <p v-if="isTooLarge" class="text-sm text-muted">
      A Test Run takes at most {{ maxTestRunFiles }} Test Specs. Narrow the list down to run it.
    </p>
    <UButton
      label="Run these tests"
      icon="i-lucide-play"
      :disabled="isTooLarge || total === 0"
      :loading="opening"
      @click="handleRun"
    />
  </div>
</template>
