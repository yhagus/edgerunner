<script setup lang="ts">
import type { AccordionItem } from '@nuxt/ui'

definePageMeta({
  permission: 'roles:read',
  navigation: {
    section: 'administration',
    label: 'Roles',
    icon: 'i-lucide-shield-check',
    order: 20,
  },
})

const { data: roles, error, status, refresh } = useRoles()

const items = computed(
  () =>
    roles.value.map((role) => ({
      label: roleLabel(role.name),
      value: role.id,
      description: role.description,
      isSystem: role.isSystem,
      permissionCount: role.permissions.length,
      resources: groupPermissions(role.permissions),
    })) satisfies AccordionItem[],
)
</script>

<template>
  <AppPage title="Roles">
    <p class="max-w-prose text-sm text-muted">
      A role is a set of permissions. An account can have several and may do what any of them
      allows.
    </p>

    <RequestError v-if="error" title="The roles could not load" :error="error" @retry="refresh()" />
    <div
      v-else-if="status === 'pending'"
      role="status"
      aria-label="Loading roles"
      class="space-y-2"
    >
      <USkeleton v-for="line in 3" :key="line" class="h-16" />
    </div>
    <UAccordion
      v-else
      type="multiple"
      :items="items"
      class="rounded-md border border-default px-4"
      :ui="{ trigger: 'py-3' }"
    >
      <template #default="{ item }">
        <span class="flex flex-wrap items-center gap-2">
          {{ item.label }}
          <UBadge v-if="item.isSystem" label="System" color="neutral" variant="subtle" />
        </span>
        <span class="block font-normal text-muted">{{ item.description }}</span>
      </template>
      <template #trailing="{ item, ui, open }">
        <span class="ms-auto shrink-0 ps-4 font-normal text-muted tabular-nums">
          {{ item.permissionCount }} permissions
        </span>
        <UIcon
          name="i-lucide-chevron-down"
          class="size-4 shrink-0 text-dimmed transition-transform"
          :class="{ 'rotate-180': open }"
        />
      </template>
      <template #body="{ item }">
        <dl class="grid gap-x-8 gap-y-2 text-sm sm:grid-cols-2 xl:grid-cols-3">
          <div v-for="{ resource, actions } in item.resources" :key="resource">
            <dt class="text-default first-letter:uppercase">{{ resource }}</dt>
            <dd class="text-muted">{{ actions.join(', ') }}</dd>
          </div>
        </dl>
      </template>
    </UAccordion>
  </AppPage>
</template>
