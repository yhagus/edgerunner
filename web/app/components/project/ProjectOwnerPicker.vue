<script setup lang="ts">
import type { Schemas } from '~/api/api-client'

type User = Schemas['InvitableUser']

/** Chooses who gets a Project, among the people that `find` says can own it. */
defineProps<{
  title: string
  description: string
  lookupKey: string
  find: (search: string) => Promise<User[]>
  minLength?: number
  /** Explains what to do when nobody can own the Project. */
  emptyAdvice: string
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ choose: [user: User] }>()

const search = ref('')
watch(open, () => (search.value = ''))

function handleChoose(user: User) {
  open.value = false
  emit('choose', user)
}
</script>

<template>
  <UModal v-model:open="open" :title="title" :description="description">
    <template #body>
      <UserLookup
        v-model:search="search"
        :lookup-key="lookupKey"
        list-label="Possible owners"
        :find="find"
        :min-length="minLength"
      >
        <template #action="{ user }">
          <UButton
            class="shrink-0"
            label="Choose"
            :aria-label="`Choose ${user.name}`"
            color="neutral"
            variant="outline"
            @click="handleChoose(user)"
          />
        </template>
        <template #empty="{ searched }">
          <UEmpty
            role="status"
            variant="naked"
            icon="i-lucide-user-search"
            :title="
              searched
                ? `Nobody who can own this Project matches “${searched}”`
                : 'No member can own this Project yet'
            "
            :description="emptyAdvice"
          />
        </template>
      </UserLookup>
    </template>
  </UModal>
</template>
