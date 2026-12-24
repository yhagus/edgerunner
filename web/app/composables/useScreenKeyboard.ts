import { useEventListener } from '@vueuse/core'

/** Leaves the screen of a live browser, whatever keys the browser there gets. */
export const leaveScreenKeys = ['Ctrl', 'Alt', 'Enter']

/**
 * Lets the user leave the screen in `container`, which takes every other key,
 * also Tab and Escape. `onLeave` moves the focus elsewhere.
 */
export function useScreenKeyboard(
  container: Readonly<Ref<HTMLElement | null>>,
  onLeave: () => void,
) {
  const heldKeyCodes = new Set<string>()

  function handleKeyDown(event: KeyboardEvent) {
    if (event.key === 'Enter' && event.ctrlKey && event.altKey) {
      event.preventDefault()
      event.stopPropagation()
      onLeave()
    } else heldKeyCodes.add(event.code)
  }

  /**
   * noVNC lets go of the held keys when the window loses the focus, but not when
   * only the screen does: Ctrl would stay down in the browser.
   */
  function handleFocusOut({ target }: FocusEvent) {
    const codes = [...heldKeyCodes]
    heldKeyCodes.clear()
    for (const code of codes) target?.dispatchEvent(new KeyboardEvent('keyup', { code }))
  }

  // Before noVNC, which stops every key event.
  const capture = { capture: true }
  useEventListener(container, 'keydown', handleKeyDown, capture)
  useEventListener(container, 'keyup', ({ code }) => heldKeyCodes.delete(code), capture)
  useEventListener(container, 'focusout', handleFocusOut)
}
