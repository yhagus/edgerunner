<script setup lang="ts">
/** The detail behind the figures, as much of it as the audience is shown. */
const props = defineProps<{ content: ReportContent; isShown: (section: string) => boolean }>()

const scopeChanges = computed(() => props.content.scopeChanges.map(scopeItem))
</script>

<template>
  <div class="space-y-10">
    <section v-if="scopeChanges.length > 0" class="space-y-2">
      <h3 class="font-semibold text-highlighted">Approved Scope Changes</h3>
      <ul aria-label="Approved Scope Changes" class="space-y-2 text-sm">
        <li v-for="item in scopeChanges" :key="item.key" class="wrap-anywhere">
          <p>{{ item.text }}</p>
          <p v-if="item.detail">{{ item.detail }}</p>
        </li>
      </ul>
    </section>

    <section v-if="isShown('areas')" class="space-y-4">
      <ProgressBreakdown
        caption="By Business Area"
        group-label="Business Area"
        :rows="areaRows(content.areas)"
      />
      <ProgressBreakdown
        caption="By priority"
        group-label="Priority"
        :rows="priorityRows(content.priorities)"
      />
    </section>

    <section v-if="isShown('requirements')" class="space-y-3">
      <h3 class="font-semibold text-highlighted">Current scope</h3>
      <ul aria-label="Current scope" class="space-y-3">
        <li
          v-for="requirement in content.requirements"
          :key="requirement.requirementId"
          class="space-y-1 rounded-md border border-default p-3 text-sm"
        >
          <p class="wrap-anywhere text-highlighted">
            <span class="font-mono">{{ requirement.reference }}</span> {{ requirement.title }}
          </p>
          <VerificationBadge :labels="requirementOutcomes" :value="requirement.outcome" />
          <p class="wrap-anywhere whitespace-pre-wrap text-muted">{{ requirement.description }}</p>
          <ul v-if="isShown('criteria')" class="list-disc pl-5">
            <li
              v-for="criterion in requirement.criteria"
              :key="criterion.criterionId"
              class="wrap-anywhere"
            >
              {{ criterion.text }}: {{ criterionStateLabel(criterion.state) }}
              <template v-if="!criterion.mandatory">(optional)</template>
            </li>
          </ul>
        </li>
      </ul>
      <p v-for="exclusion in content.exclusions" :key="exclusion" class="text-sm wrap-anywhere">
        Excluded: {{ exclusion }}
      </p>
    </section>

    <section v-if="isShown('original_scope')" class="space-y-2">
      <h3 class="font-semibold text-highlighted">Original scope</h3>
      <ul aria-label="Original scope" class="list-disc pl-5 text-sm">
        <li
          v-for="requirement in content.originalScope"
          :key="requirement.requirementId"
          class="wrap-anywhere"
        >
          <span class="font-mono">{{ requirement.reference }}</span> {{ requirement.title }}
        </li>
      </ul>
      <p
        v-for="exclusion in content.originalExclusions"
        :key="exclusion"
        class="text-sm wrap-anywhere"
      >
        Excluded: {{ exclusion }}
      </p>
    </section>

    <section v-if="isShown('evidence')" class="space-y-2">
      <h3 class="font-semibold text-highlighted">Selected evidence</h3>
      <p v-if="content.evidence.length === 0" class="text-sm text-muted">
        No evidence was selected.
      </p>
      <ul v-else aria-label="Selected evidence" class="space-y-2 text-sm">
        <li v-for="evidence in content.evidence" :key="evidence.id" class="wrap-anywhere">
          <p>
            <span class="font-mono">{{ evidence.reference }}</span> {{ evidence.criterionText }}:
            {{ attemptResultLabel(evidence.result) }} on {{ evidence.observedOn }}
          </p>
          <p class="whitespace-pre-wrap text-muted">{{ evidence.observation }}</p>
        </li>
      </ul>
    </section>
  </div>
</template>
