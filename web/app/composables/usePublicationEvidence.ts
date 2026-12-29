import type { Schemas } from '~/api/api-client'

function emptySelection(): Schemas['ScreenshotSelection'] {
  return {
    images: [],
    videos: [],
    reviewedVideos: [],
    confirmed: false,
    downloads: false,
    videoDownloads: false,
    pdf: false,
  }
}

export function usePublicationEvidence() {
  const project = useProject()
  const evidence = ref(emptySelection())
  const recordings = ref<Record<string, string>>({})
  const previews = ref<Record<string, string>>({})
  const policyNotice = ref('')
  function restoreEvidence(saved?: Schemas['ScreenshotSelection'] | null) {
    const selection = saved ? { ...saved, confirmed: false, reviewedVideos: [] } : emptySelection()
    const policy = project.value.sharingSettings
    policyNotice.value = ''
    if (
      !policy.allowDownloads &&
      (selection.downloads || selection.videoDownloads || selection.pdf)
    ) {
      selection.pdf = false
      selection.downloads = false
      selection.videoDownloads = false
      policyNotice.value =
        'The Project no longer allows downloads. Download permissions have been cleared.'
    }
    evidence.value = selection
    previews.value = {}
    recordings.value = {}
  }
  return { evidence, previews, recordings, restoreEvidence, policyNotice }
}
