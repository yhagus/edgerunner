<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'

/** Creates an account, or edits `user` when there is one. */
const props = defineProps<{ user?: Schemas['UserView'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()

const saveErrors = { USER_EMAIL_TAKEN: 'Another account already uses this email address.' }

const schema = computed(() =>
  v.object({
    name: personNameSchema,
    email: emailSchema,
    password: props.user ? v.union([v.literal(''), newPasswordSchema]) : newPasswordSchema,
    roleIds: v.pipe(v.array(v.string()), v.minLength(1, 'Choose at least one role')),
  }),
)

const api = useApi()
const toast = useToast()
const { profile, reloadProfile } = useSession()
const { data: roles, error: rolesError, refresh: reloadRoles } = useRoles()

const account = reactive({ name: '', email: '', password: '', roleIds: [] as string[] })
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

const roleOptions = computed(() =>
  roles.value.map(({ id, name, description }) => ({
    value: id,
    label: roleLabel(name),
    description,
  })),
)

watch(open, (isOpen) => {
  if (!isOpen) return
  failure.value = undefined
  Object.assign(account, {
    name: props.user?.name ?? '',
    email: props.user?.email ?? '',
    password: '',
    roleIds: props.user?.roles.map((role) => role.id) ?? [],
  })
})

async function handleSubmit({ data }: FormSubmitEvent<v.InferOutput<typeof schema.value>>) {
  failure.value = undefined
  saving.value = true
  try {
    const saved = await save(data)
    if (saved.id === profile.value?.id) await reloadProfile()
    toast.add({
      title: props.user ? `Saved ${saved.name}` : `Created ${saved.name}`,
      color: 'success',
    })
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error, saveErrors)
    return
  } finally {
    saving.value = false
  }
  open.value = false
  emit('saved')
}

function save({ name, email, password, roleIds }: v.InferOutput<typeof schema.value>) {
  if (!props.user) {
    // The administrator vouches for the address, so no mail has to confirm it.
    const body = { name, email, password, roleIds, emailVerified: true }
    return unwrap(api.POST('/api/v1/users', { body }))
  }
  return unwrap(
    api.PATCH('/api/v1/users/{id}', {
      params: { path: { id: props.user.id } },
      body: { name, email, roleIds, password: password || undefined },
    }),
  )
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="user ? `Edit ${user.name}` : 'Create user'"
    :description="
      user ? 'Role changes apply immediately.' : 'Share the password with them privately.'
    "
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="user-form"
        ref="form"
        :schema="schema"
        :state="account"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Name" name="name">
          <UInput v-model="account.name" autocomplete="off" class="w-full" />
        </UFormField>
        <UFormField label="Email" name="email">
          <UInput v-model="account.email" type="email" autocomplete="off" class="w-full" />
        </UFormField>
        <UFormField
          :label="user ? 'New password' : 'Password'"
          name="password"
          :help="user ? 'Leave empty to keep the current one' : 'At least 8 characters'"
        >
          <UInput
            v-model="account.password"
            type="password"
            autocomplete="new-password"
            class="w-full"
          />
        </UFormField>
        <RequestError
          v-if="rolesError"
          title="The roles could not load"
          :error="rolesError"
          @retry="reloadRoles()"
        />
        <UFormField v-else name="roleIds">
          <UCheckboxGroup v-model="account.roleIds" legend="Roles" :items="roleOptions" />
        </UFormField>
      </UForm>
    </template>
    <template #footer>
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton
        type="submit"
        form="user-form"
        :label="user ? 'Save' : 'Create user'"
        :loading="saving"
      />
    </template>
  </USlideover>
</template>
