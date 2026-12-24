import type { FormError } from '@nuxt/ui'
import { describeError, formErrors } from '~/api/api-error'

/** What this uses of `<UForm ref="form">`. */
interface SaveForm {
  setErrors: (errors: FormError[]) => void
  clear: (path?: string | RegExp) => void
  submit: () => Promise<void>
}

interface SaveFormOptions {
  /** Whether the dialog with the form is open, if it is in one. Bind `dialog` to it then. */
  open?: Ref<boolean>
  /** Wording for the API codes that saving can receive. */
  errorMessages?: MaybeRefOrGetter<Record<string, string>>
  /** Finds the fields that the API refused, when it names them in another way than the form. */
  fieldErrors?: (error: unknown) => FormError[]
}

/**
 * Saves a `<UForm ref="form">`, and shows why that failed. Until the answer is
 * there, the dialog of the form cannot be closed: a late one would close it
 * after it was opened for something else.
 */
export function useSaveForm({
  open,
  errorMessages = {},
  fieldErrors = formErrors,
}: SaveFormOptions = {}) {
  const form = useTemplateRef<SaveForm>('form')
  const saving = ref(false)
  const failure = ref<string>()

  if (open) watch(open, () => (failure.value = undefined))

  /** Runs `save`, which also does what follows a success. */
  async function submit(save: () => Promise<void>) {
    if (saving.value) return
    failure.value = undefined
    saving.value = true
    try {
      await save()
    } catch (error) {
      form.value?.setErrors(fieldErrors(error))
      failure.value = describeError(error, toValue(errorMessages))
    } finally {
      saving.value = false
    }
  }

  /** For `v-bind` on the `<USlideover>` or `<UModal>`. */
  const dialog = computed(() => ({
    dismissible: !saving.value,
    close: { disabled: saving.value },
  }))

  return { form, saving, failure, submit, dialog }
}
