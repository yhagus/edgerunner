<script setup lang="ts">
import { unwrap } from '~/api/api-client'

definePageMeta({
  permission: 'projects:read',
  navigation: {
    section: 'project',
    label: 'Sharing settings',
    icon: 'i-lucide-share-2',
    order: 81,
  },
})

const project = useProject()
const refreshProject = useProjectRefresh()
const api = useApi()
const toast = useToast()
const settings = ref({ ...project.value.sharingSettings })
const owner = computed(() => project.value.access.relationship === 'owner')
const saving = ref(false)
const error = ref<unknown>()
const expiryOptions = [1, 7, 30, 90]

async function save() {
  saving.value = true
  error.value = undefined
  try {
    await unwrap(
      api.PATCH('/api/v1/projects/{id}', {
        params: { path: { id: project.value.id } },
        body: { sharingSettings: settings.value },
      }),
    )
    await refreshProject()
    settings.value = { ...project.value.sharingSettings }
    toast.add({ title: 'Sharing settings saved', color: 'success' })
  } catch (cause) {
    error.value = cause
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="max-w-2xl space-y-5">
    <div>
      <h2 class="text-xl font-semibold">Sharing settings</h2>
      <p class="text-sm text-muted">
        Set the limits for future Shared Reports. Only the Project Owner can change these settings.
      </p>
    </div>
    <p class="text-sm text-muted">
      Recipient access is not available yet. Downloads will start off for each new link.
    </p>
    <RequestError v-if="error" title="Settings could not be saved" :error="error" @retry="save" />
    <form class="space-y-5" @submit.prevent="save">
      <fieldset :disabled="!owner || saving" class="space-y-4">
        <label class="flex gap-2"
          ><input v-model="settings.enabled" type="checkbox" /> Enable public sharing</label
        >
        <label class="flex gap-2"
          ><input v-model="settings.qaEngineersMayPublish" type="checkbox" /> Allow QA Engineers to
          publish</label
        >
        <label class="flex gap-2"
          ><input v-model="settings.requirePasswords" type="checkbox" /> Require passwords</label
        >
        <label class="block"
          >Default expiry
          <select
            v-model.number="settings.defaultExpiryDays"
            class="ml-2 rounded border border-default p-2"
          >
            <option v-for="days in expiryOptions" :key="days" :value="days">{{ days }} days</option>
          </select>
        </label>
        <label class="block"
          >Maximum expiry
          <select
            v-model.number="settings.maxExpiryDays"
            class="ml-2 rounded border border-default p-2"
          >
            <option v-for="days in expiryOptions" :key="days" :value="days">{{ days }} days</option>
          </select>
        </label>
        <label class="flex gap-2"
          ><input v-model="settings.allowPermanent" type="checkbox" /> Allow permanent links for the
          Project Owner</label
        >
        <label class="flex gap-2"
          ><input v-model="settings.allowEvidence" type="checkbox" /> Allow evidence</label
        >
        <label class="flex gap-2"
          ><input v-model="settings.allowDownloads" type="checkbox" /> Allow downloads</label
        >
      </fieldset>
      <UButton v-if="owner" type="submit" label="Save settings" :loading="saving" />
    </form>
  </section>
</template>
