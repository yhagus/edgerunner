import { Compartment, EditorState, Text } from '@codemirror/state'
import type { Extension } from '@codemirror/state'
import { EditorView } from '@codemirror/view'

interface Code {
  lines: string[]
  /** Its name decides the language. */
  path: string
  extensions: Extension
}

/**
 * Shows read-only code in `container`. CodeMirror renders only the lines in
 * sight, so the size of the code hardly matters. `onShow` runs whenever other
 * code takes its place.
 */
export function useCodeView(
  container: Readonly<ShallowRef<HTMLElement | null>>,
  code: () => Code,
  onShow?: (view: EditorView) => void,
): Readonly<ShallowRef<EditorView | undefined>> {
  const view = shallowRef<EditorView>()
  const language = new Compartment()

  async function show({ lines, path, extensions }: Code) {
    if (!view.value) return
    view.value.setState(
      EditorState.create({
        // Not from a string, where CodeMirror would also break lines at a
        // lone carriage return, and count them differently than Git.
        doc: Text.of(lines),
        extensions: [EditorState.readOnly.of(true), codeAppearance, language.of([]), extensions],
      }),
    )
    onShow?.(view.value)

    const shownDocument = view.value.state.doc
    const loaded = await loadLanguage(path)
    // Other code may have taken its place meanwhile.
    if (!loaded || view.value?.state.doc !== shownDocument) return
    view.value.dispatch({ effects: language.reconfigure(loaded) })
  }

  onMounted(() => {
    view.value = new EditorView({ parent: container.value ?? undefined })
    void show(code())
  })
  watch(code, (changed) => void show(changed))
  onBeforeUnmount(() => {
    view.value?.destroy()
    view.value = undefined
  })

  return view
}
