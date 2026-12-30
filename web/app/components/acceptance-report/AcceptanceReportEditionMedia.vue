<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
import { describeError } from '~/api/api-error'

/** One screenshot or recording of an edition or of its preview. */
const props = defineProps<{
  media: Schemas['ReportEditionMedia']
  caption: string
  /** Tells the files of one draft or edition from those of another. */
  sourceKey: string
  load: (mediaId: string) => Promise<Schemas['ReportMediaContent']>
}>()

const { src, error } = useReportMediaSource(
  () => `${props.sourceKey}-${props.media.id}`,
  () => props.load(props.media.id),
)
</script>

<template>
  <figure class="space-y-2">
    <p v-if="error" role="alert" class="text-sm text-error">{{ describeError(error) }}</p>
    <video v-else-if="src && media.kind === 'video'" controls :src="src" class="w-full" />
    <img v-else-if="src" :src="src" :alt="caption" class="w-full" />
    <figcaption class="text-sm wrap-anywhere text-muted">{{ caption }}</figcaption>
  </figure>
</template>
