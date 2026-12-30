<script setup lang="ts">
/** One issued revision, as its recipient reads it. */
definePageMeta({ permission: 'user_acceptance:read' })

const route = useRoute()
const editionId = String(route.params.editionId)
const { projectId, readEdition, readEditionMedia } = useAcceptanceReports()

const {
  data: edition,
  error,
  refresh,
} = useAsyncData(`acceptance-report-edition-${projectId}-${editionId}`, () =>
  readEdition(editionId),
)
</script>

<template>
  <div class="max-w-3xl space-y-6">
    <UButton
      :to="editionsLink(projectId)"
      label="All revisions"
      icon="i-lucide-arrow-left"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />

    <RequestError
      v-if="error"
      title="The revision could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!edition" role="status" aria-label="Loading the revision">
      <USkeleton class="h-64 w-full" />
    </div>
    <template v-else>
      <header class="space-y-1">
        <h2 class="text-lg font-semibold text-highlighted">{{ editionLabel(edition) }}</h2>
        <p class="text-sm text-muted">
          Issued by {{ edition.issuedBy.name }} on
          <NuxtTime :datetime="edition.issuedAt" date-style="medium" time-style="short" />.
        </p>
        <p class="text-sm wrap-anywhere whitespace-pre-wrap">Reason: {{ edition.reason }}</p>
        <div class="flex flex-wrap gap-4 text-sm">
          <ULink :to="reportLink(projectId, edition.reportId)" class="underline">Open draft</ULink>
          <ULink :to="reviewLink(projectId, edition.reviewId)" class="underline">Open review</ULink>
        </div>
      </header>
      <div class="rounded-md border border-default p-4 sm:p-6">
        <AcceptanceReportRecipientView
          :content="edition.content"
          :media="edition.media"
          :source-key="`edition-${edition.id}`"
          :load="(mediaId) => readEditionMedia(editionId, mediaId)"
        />
      </div>
    </template>
  </div>
</template>
