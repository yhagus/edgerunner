import { refDebounced } from '@vueuse/core'

const searchDelayMilliseconds = 250

/**
 * The text of a search field whose settled value lives in the address.
 * `searched` reads it from there and `search` puts it there.
 */
export function useSearchText(
  searched: () => string | undefined,
  search: (text: string | undefined) => void,
): Ref<string> {
  const typed = ref(searched() ?? '')
  const settled = refDebounced(typed, searchDelayMilliseconds)
  /** What the address has because of this field. */
  let chosen = typed.value

  watch(settled, (text) => {
    const wanted = text.trim()
    if (wanted === chosen) return
    chosen = wanted
    search(wanted || undefined)
  })
  // The way back, or a link to the whole list, changes the address by itself.
  watch(
    () => searched() ?? '',
    (text) => {
      if (text === chosen) return
      chosen = text
      typed.value = text
    },
  )
  return typed
}
