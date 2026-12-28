<script setup lang="ts">
import { refDebounced } from '@vueuse/core'
import type { Schemas } from '~/api/api-client'

type User = Schemas['InvitableUser']

/**
 * Finds people for one purpose, such as an invitation. `find` asks the API who
 * qualifies, and the `action` slot offers what to do with each of them:
 *
 *     <UserLookup v-model:search="search" lookup-key="..." list-label="People to invite" :find="find">
 *       <template #action="{ user }"><UButton label="Invite" /></template>
 *       <template #empty><UEmpty title="Nobody to invite" /></template>
 *     </UserLookup>
 */
const props = withDefaults(
  defineProps<{
    /** Tells this lookup from others, as the key of `useAsyncData`. */
    lookupKey: string
    listLabel: string
    /** Gets the trimmed text of the search field. */
    find: (search: string) => Promise<User[]>
    /** How many characters `find` needs. With 0 it also lists people before a search. */
    minLength?: number
  }>(),
  { minLength: 0 },
)
const search = defineModel<string>('search', { required: true })

defineSlots<{
  action(props: { user: User }): unknown
  /** Explains why nobody qualifies. */
  empty(props: { searched: string }): unknown
  /** Shown above the results, for example after a failed action. */
  notice?(): unknown
}>()

// The API's limits, see api/project/v1/project_member.proto.
const maxLength = 100
const resultLimit = 10
const searchDelayMilliseconds = 250

const wanted = computed(() => search.value.trim())
const settled = refDebounced(wanted, searchDelayMilliseconds)

const { data, error, refresh } = useAsyncData(
  props.lookupKey,
  async () => {
    const searched = settled.value
    const users = searched.length < props.minLength ? [] : await props.find(searched)
    return { searched, users }
  },
  { watch: [settled] },
)
/** Undefined until the answer for the typed text is there. */
const users = computed(() => (data.value?.searched === wanted.value ? data.value.users : undefined))

defineExpose({ refresh })
</script>

<template>
  <div class="space-y-4">
    <UFormField label="Name or email address">
      <UInput
        v-model="search"
        type="search"
        icon="i-lucide-search"
        autocomplete="off"
        autofocus
        :maxlength="maxLength"
        class="w-full"
      />
    </UFormField>

    <slot name="notice" />

    <p v-if="wanted.length < minLength" class="text-sm text-muted">
      Type at least {{ minLength }} characters to find somebody.
    </p>
    <RequestError v-else-if="error" title="The search failed" :error="error" @retry="refresh()" />
    <p v-else-if="!users" role="status" class="text-sm text-muted">Searching…</p>
    <slot v-else-if="users.length === 0" name="empty" :searched="wanted" />
    <template v-else>
      <ul
        role="list"
        :aria-label="listLabel"
        class="divide-y divide-default rounded-md border border-default"
      >
        <li
          v-for="user in users"
          :key="user.id"
          class="flex items-center justify-between gap-4 p-3"
        >
          <div class="min-w-0 text-sm">
            <p class="font-medium wrap-anywhere text-highlighted">{{ user.name }}</p>
            <p class="wrap-anywhere text-muted">{{ user.email }}</p>
          </div>
          <slot name="action" :user="user" />
        </li>
      </ul>
      <p v-if="users.length === resultLimit" class="text-xs text-muted">
        Only the first {{ resultLimit }} people are shown. Type more to narrow the search.
      </p>
    </template>
  </div>
</template>
