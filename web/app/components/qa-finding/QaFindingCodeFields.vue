<script setup lang="ts">
/** The code references of a QA Finding. One to code that is gone stays until it is removed. */
const references = defineModel<LinkedCode[]>({ required: true })

/** The API's limit, see api/project/v1/qa_finding.proto. */
const maxReferences = 20

const { can } = useProjectPermissions()

function handleAdd(reference: LinkedCode) {
  references.value = [...references.value, reference]
}

function remove(index: number) {
  references.value = references.value.toSpliced(index, 1)
}
</script>

<template>
  <fieldset v-if="can('tracked_repositories:read') || references.length > 0" class="space-y-2">
    <legend class="text-sm font-medium">Code</legend>
    <ul
      v-if="references.length > 0"
      role="list"
      aria-label="Code references"
      class="divide-y divide-default rounded-md border border-default"
    >
      <li
        v-for="(reference, index) in references"
        :key="index"
        :aria-label="codeLocation(reference)"
        class="flex items-start gap-2 py-2 ps-3 pe-1"
      >
        <!-- The API names the part that it refuses, such as `codeReferences.0.path`. -->
        <div class="min-w-0 flex-1 text-xs">
          <UFormField :name="`codeReferences.${index}.path`">
            <span class="font-mono wrap-anywhere text-highlighted">{{ reference.path }}</span>
          </UFormField>
          <UFormField :name="`codeReferences.${index}.startLine`">
            <span class="text-muted">{{ linesLabel(reference) }}</span>
          </UFormField>
          <!-- Only a field with exactly this name shows what the API says about it. -->
          <UFormField :name="`codeReferences.${index}.endLine`" />
          <UFormField :name="`codeReferences.${index}.repositoryId`">
            <span class="wrap-anywhere text-muted">
              {{ reference.repositoryName }}{{ reference.available ? '' : ' (deleted)' }}
            </span>
          </UFormField>
          <UFormField v-if="reference.branch" :name="`codeReferences.${index}.branch`">
            <span class="wrap-anywhere text-muted">Branch {{ reference.branch }}</span>
          </UFormField>
          <UFormField :name="`codeReferences.${index}.commit`">
            <span class="text-muted">
              Commit <code :title="reference.commit">{{ shortSha(reference.commit) }}</code>
            </span>
          </UFormField>
        </div>
        <UButton
          icon="i-lucide-x"
          color="neutral"
          variant="ghost"
          :aria-label="`Remove ${codeLocation(reference)}`"
          @click="remove(index)"
        />
      </li>
    </ul>
    <UFormField v-if="can('tracked_repositories:read')" name="codeReferences">
      <QaFindingCodePicker :disabled="references.length >= maxReferences" @pick="handleAdd" />
    </UFormField>
  </fieldset>
</template>
