import type { InjectionKey } from 'vue'
import type { Permission } from '~/utils/permission'

const readOnlyKey: InjectionKey<Ref<boolean>> = Symbol('review is read-only')

/** Takes every editing action away from the parts of a review below this component. */
export function provideReviewReadOnly(isReadOnly: Ref<boolean>) {
  provide(readOnlyKey, isReadOnly)
}

/** What the user may change in the review shown: nothing once it is read-only. */
export function useReviewEditing() {
  const { can, askOwner } = useProjectPermissions()
  const isReadOnly = inject(readOnlyKey, ref(false))
  return {
    isReadOnly,
    canEdit: (permission: Permission) => !isReadOnly.value && can(permission),
    askOwner,
  }
}
