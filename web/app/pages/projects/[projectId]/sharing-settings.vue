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
const branding = ref({ ...project.value.reportBranding })
const owner = computed(() => project.value.access.relationship === 'owner')
const saving = ref(false)
const error = ref<unknown>()
const expiryOptions = [1, 7, 30, 90]
const logoError = ref('')
function selectLogo(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  if (!['image/png', 'image/jpeg'].includes(file.type) || file.size > 262144) {
    logoError.value = 'Choose a PNG or JPEG image up to 256 KB.'
    input.value = ''
    return
  }
  logoError.value = ''
  const reader = new FileReader()
  reader.addEventListener(
    'load',
    () => {
      branding.value.logoDataUrl = String(reader.result)
    },
    { once: true },
  )
  reader.readAsDataURL(file)
}

async function save() {
  if (project.value.sharingSettings.enabled && !settings.value.enabled) {
    const confirmed = window.confirm(
      'Disable public sharing? This permanently revokes every Shared Report link, including expired links. Re-enabling sharing will not restore them.',
    )
    if (!confirmed) {
      settings.value.enabled = true
      return
    }
  }
  saving.value = true
  error.value = undefined
  try {
    await unwrap(
      api.PATCH('/api/v1/projects/{id}', {
        params: { path: { id: project.value.id } },
        body: { sharingSettings: settings.value, reportBranding: branding.value },
      }),
    )
    await refreshProject()
    settings.value = { ...project.value.sharingSettings }
    branding.value = { ...project.value.reportBranding }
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
      <fieldset :disabled="!owner || saving" class="space-y-4">
        <legend class="font-semibold">Report branding</legend>
        <label class="block"
          >Logo <input type="file" accept="image/png,image/jpeg" @change="selectLogo"
        /></label>
        <p v-if="logoError" role="alert">{{ logoError }}</p>
        <img
          v-if="branding.logoDataUrl"
          :src="branding.logoDataUrl"
          alt="Selected report logo"
          class="max-h-24 max-w-full"
        />
        <button
          v-if="branding.logoDataUrl"
          type="button"
          class="underline"
          @click="branding.logoDataUrl = ''"
        >
          Remove logo
        </button>

        <label class="block"
          >Organization name
          <input
            v-model="branding.organizationName"
            maxlength="200"
            class="block w-full rounded border border-default p-2"
        /></label>
        <label class="block"
          >Accent color
          <input
            v-model="branding.accentColor"
            placeholder="#123456"
            pattern="(#[0-9a-fA-F]{6})?"
            class="block w-full rounded border border-default p-2"
        /></label>
        <label class="block"
          >Report footer
          <textarea
            v-model="branding.footer"
            maxlength="2000"
            class="block w-full rounded border border-default p-2"
          />
        </label>
        <label class="block"
          >Confidentiality notice
          <textarea
            v-model="branding.confidentialityNotice"
            maxlength="2000"
            class="block w-full rounded border border-default p-2"
          />
        </label>
      </fieldset>
      <UButton v-if="owner" type="submit" label="Save settings" :loading="saving" />
    </form>
  </section>
</template>
