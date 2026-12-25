<script setup lang="ts">
/** Says which files of a Test Run are not among its Test Artifacts, and why. */
defineProps<{ run: Pick<TestRun, 'omittedArtifacts' | 'omittedArtifactCount'> }>()

const reasons: Record<string, string> = {
  limit_reached: 'The run left more than one Test Run may store',
  not_redactable: 'Too large or damaged, so secrets could not be removed from it',
  unsupported: 'Not a regular file, or its name cannot be served',
  session_unknown:
    'It may contain the session of a person who had control, which could not be read',
  storage_failed: 'The storage of the platform failed',
  interrupted: 'The platform was stopped before it was stored',
}

function reasonText(reason: string): string {
  return reasons[reason] ?? 'It could not be stored'
}
</script>

<template>
  <section aria-label="Files that were not stored" class="rounded-md bg-warning/10 p-4 text-sm">
    <h3 class="font-medium text-highlighted">
      {{
        run.omittedArtifactCount === 1
          ? '1 file was not stored'
          : `${run.omittedArtifactCount} files were not stored`
      }}
    </h3>
    <ul role="list" class="mt-2 space-y-1">
      <li v-for="{ name, size, reason } in run.omittedArtifacts" :key="name">
        <span class="font-mono text-xs break-all">{{ name }}</span>
        <span class="ms-1.5 text-muted">
          {{ size > 0 ? `(${byteSize(size)})` : '' }} {{ reasonText(reason) }}
        </span>
      </li>
    </ul>
    <p v-if="run.omittedArtifactCount > run.omittedArtifacts.length" class="mt-2 text-muted">
      and {{ run.omittedArtifactCount - run.omittedArtifacts.length }} more
    </p>
  </section>
</template>
