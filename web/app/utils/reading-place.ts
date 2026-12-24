/** What the user is probably reading: the text in the middle of a scrolling element. */
export interface ReadingPlace {
  element: Element
  /** How far down in the element the place is, from 0 to 1. */
  share: number
  /** Where that is in the window, in pixels from the top. */
  y: number
}

export function readingPlaceIn(container: Element): ReadingPlace {
  const { top, height } = container.getBoundingClientRect()
  const y = top + height / 2
  const element = innermostAt(container, y)
  const box = element.getBoundingClientRect()
  return { element, share: box.height > 0 ? (y - box.top) / box.height : 0, y }
}

/** Scrolls so that the place is where it was in the window, whatever the size of the text is now. */
export function returnToReadingPlace(container: Element, { element, share, y }: ReadingPlace) {
  if (!container.contains(element)) return
  const box = element.getBoundingClientRect()
  container.scrollBy({ top: box.top + box.height * share - y })
}

function innermostAt(parent: Element, y: number): Element {
  const child = [...parent.children].find((element) => {
    const { top, bottom } = element.getBoundingClientRect()
    return top <= y && y < bottom
  })
  return child ? innermostAt(child, y) : parent
}
