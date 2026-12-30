/** Every Acceptance Review of the Project, to choose one. `key` names the picker. */
export function useReviewChoices(key: string) {
  const { listReviews, projectId } = useAcceptanceReviews()
  const { data, error, refresh } = useAsyncData(`${key}-${projectId}`, () =>
    readAllPages((page) => listReviews({ page, limit: 100 })),
  )

  function itemsOf(status: 'draft' | 'confirmed') {
    return computed(() =>
      (data.value ?? [])
        .filter((review) => review.status === status)
        .map(({ id, name }) => ({ value: id, label: name })),
    )
  }

  return {
    reviews: data,
    confirmedItems: itemsOf('confirmed'),
    draftItems: itemsOf('draft'),
    error,
    refresh,
  }
}
