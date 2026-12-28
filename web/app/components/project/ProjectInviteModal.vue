<script setup lang="ts">
/** Invites people to a Project, and stays open to invite several. */
defineProps<{ projectId: string }>()
const open = defineModel<boolean>('open', { required: true })
/** Somebody was invited, or turned out to have been invited or deactivated meanwhile. */
const emit = defineEmits<{ changed: [] }>()
</script>

<template>
  <UModal
    v-model:open="open"
    title="Invite a member"
    description="They see the whole Project at once, except for the Chat Threads of others. Their role decides what they can do in it."
  >
    <template #body>
      <ProjectInviteSearch :project-id="projectId" @changed="emit('changed')" />
    </template>
  </UModal>
</template>
