<script setup lang="ts">
/** Says in words and with the next times when a schedule is due. */
const props = defineProps<{ schedule: CronSchedule }>()

const previewedTimes = 3

const words = computed(() => cronText(props.schedule.cron))
const times = computed(() => nextCronTimes(props.schedule, previewedTimes))
</script>

<template>
  <section aria-label="Next times" class="rounded-md bg-elevated/50 p-3 text-sm">
    <p v-if="!times" class="text-muted">
      Enter five fields to see the next times: minute, hour, day of the month, month and day of the
      week.
    </p>
    <p v-else-if="times.length === 0">This date never comes.</p>
    <template v-else>
      <p class="font-medium text-highlighted">{{ words ?? 'Next times' }}</p>
      <ol class="mt-1 tabular-nums">
        <li v-for="time in times" :key="time.getTime()">
          <NuxtTime
            :datetime="time"
            weekday="short"
            day="numeric"
            month="short"
            year="numeric"
            hour="2-digit"
            minute="2-digit"
            hour-cycle="h23"
            :time-zone="schedule.timeZone"
          />
        </li>
      </ol>
      <p class="mt-1 text-muted">Times in {{ schedule.timeZone }}</p>
    </template>
  </section>
</template>
