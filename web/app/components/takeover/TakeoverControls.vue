<script setup lang="ts">
/** Says who has control of a live browser, and lets the Test Run Owner take it or hand it back. */
const props = defineProps<{
  run: TestRun
  takeover: ReturnType<typeof useTakeover>
  /** Whether the user sees the screen right now. */
  isLive: boolean
}>()
const emit = defineEmits<{
  focusScreen: []
  pressKeys: [keysyms: readonly number[]]
  /** The user took control or handed it back. The button for it is gone. */
  changed: []
}>()

const toast = useToast()
const { can } = useProjectPermissions()
const { profile } = useSession()
const {
  automation,
  claim,
  endText,
  holder,
  isHeldElsewhere,
  isHolder,
  release,
  takeoverId,
  timeLimitAt,
} = props.takeover

const automated = computed(() =>
  props.run.mode === 'exploratory' ? 'The agent waits' : 'The tests are paused',
)
const automatedLater = computed(() =>
  props.run.mode === 'exploratory' ? 'The agent waits' : 'The tests pause',
)

const automatedNext = computed(() =>
  props.run.mode === 'exploratory' ? 'the agent goes on' : 'the tests go on',
)

const who = computed(() => {
  if (isHolder.value) return 'You have control.'
  if (isHeldElsewhere.value) {
    return 'You have control in another tab or on another device. Here you only watch.'
  }
  if (holder.value) return `${holder.value.user.name} has control.`
  return endText.value ?? 'Nobody has control of the browser.'
})
const what = computed(() => {
  if (!holder.value) return testRunControlNote(props.run, profile.value?.id)
  if (isHolder.value && !props.isLive) {
    return 'Your connection broke. You keep control if it is back within a few seconds.'
  }
  if (automation.value === 'paused') return `${automated.value}.`
  return `${automatedLater.value} after the step that is under way.`
})

const mayClaim = computed(() => props.run.canControl && can('interactive_takeover:claim'))
/** While somebody has control, only they can save: it may be their own login. */
const maySave = computed(
  () => mayClaim.value && can('browser_auth_states:create') && (isHolder.value || !holder.value),
)

const changing = ref(false)

async function change(action: () => Promise<void>, failureTitle: string) {
  changing.value = true
  try {
    await action()
    emit('changed')
  } catch (error) {
    toast.add({
      title: failureTitle,
      description: describeTakeoverError(error),
      color: 'error',
    })
  } finally {
    changing.value = false
  }
}

const savingOpen = ref(false)
</script>

<template>
  <div v-if="run.preview === 'live' || endText" class="space-y-2 text-sm">
    <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
      <p role="status" class="flex min-w-0 flex-1 basis-56 items-start gap-1.5">
        <UIcon
          :name="holder ? 'i-lucide-hand' : 'i-lucide-bot'"
          class="mt-0.5 size-4 shrink-0"
          :class="isHolder ? 'text-primary' : 'text-muted'"
        />
        <span class="wrap-anywhere">
          <span :class="{ 'font-medium text-highlighted': holder }">{{ who }}</span>
          {{ what }}
        </span>
      </p>
      <div v-if="run.preview === 'live'" class="flex flex-wrap items-center gap-1">
        <UButton
          v-if="maySave"
          label="Save Auth State"
          icon="i-lucide-cookie"
          color="neutral"
          variant="ghost"
          :disabled="!isLive"
          @click="savingOpen = true"
        />
        <UButton
          v-if="isHolder"
          label="Hand back"
          icon="i-lucide-play"
          :loading="changing"
          @click="change(release, 'Control was not handed back')"
        />
        <UButton
          v-else-if="mayClaim && !holder"
          label="Take control"
          icon="i-lucide-hand"
          color="neutral"
          variant="outline"
          :disabled="!isLive"
          :loading="changing"
          @click="change(claim, 'You did not get control')"
        />
      </div>
    </div>

    <TakeoverTimeLimit v-if="holder && timeLimitAt" :time-limit-at="timeLimitAt" />
    <TakeoverKeyboard
      v-if="isHolder"
      :is-live="isLive"
      @focus-screen="emit('focusScreen')"
      @press-keys="(keysyms) => emit('pressKeys', keysyms)"
    />

    <LeavePageGuard
      :is-active="isHolder"
      title="Hand control back?"
      :description="`You still have control of the browser. Leaving this page hands it back, and ${automatedNext}.`"
      confirm-label="Hand back and leave"
      allows-query-changes
    />
    <BrowserAuthStateSaveModal
      v-if="maySave"
      v-model:open="savingOpen"
      :run="run"
      :takeover-id="takeoverId"
    />
  </div>
</template>
