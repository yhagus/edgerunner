import type { Schemas } from '~/api/api-client'

/** The `src` of a screenshot or recording that only the API can hand out. */
export function useReportMediaSource(
  key: () => string,
  load: () => Promise<Schemas['ReportMediaContent']>,
) {
  const { data, error } = useAsyncData(
    computed(() => `report-media-${key()}`),
    load,
  )
  const src = computed(
    () => data.value && `data:${data.value.contentType};base64,${data.value.data}`,
  )
  return { src, error }
}
