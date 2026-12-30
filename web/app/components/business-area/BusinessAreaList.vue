<script setup lang="ts">
/** The Business Areas of the library. Choosing one shows its requirements only. */
const props = defineProps<{ areas: BusinessArea[]; selectedId: string | undefined }>()
const emit = defineEmits<{ saved: [] }>()

const route = useRoute()
const { can } = useProjectPermissions()

const isModalOpen = ref(false)
const renamed = ref<BusinessArea>()

/** "All areas" has no area of its own. */
const entries = computed(() => [
  { id: undefined, name: 'All areas', area: undefined },
  ...props.areas.map((area) => ({ id: area.id, name: area.name, area })),
])

function areaQuery(businessAreaId: string | undefined) {
  const { area: _previous, page: _firstPageAgain, ...kept } = route.query
  return { ...kept, ...(businessAreaId && { area: businessAreaId }) }
}

function openModal(area?: BusinessArea) {
  renamed.value = area
  isModalOpen.value = true
}
</script>

<template>
  <nav aria-label="Business Areas" class="space-y-2">
    <ul class="space-y-1">
      <li v-for="entry in entries" :key="entry.id ?? 'all'" class="flex items-center gap-1">
        <ULink
          raw
          :to="{ query: areaQuery(entry.id) }"
          :aria-current="entry.id === selectedId ? 'true' : undefined"
          class="min-w-0 flex-1 rounded-md px-2 py-1 text-sm wrap-anywhere"
          :class="
            entry.id === selectedId ? 'bg-elevated font-medium text-highlighted' : 'text-muted'
          "
        >
          {{ entry.name }}
        </ULink>
        <UButton
          v-if="entry.area && can('user_acceptance:update')"
          icon="i-lucide-pencil"
          color="neutral"
          variant="ghost"
          size="xs"
          :aria-label="`Rename ${entry.name}`"
          @click="openModal(entry.area)"
        />
      </li>
    </ul>
    <UButton
      v-if="can('user_acceptance:create')"
      label="New Business Area"
      icon="i-lucide-folder-plus"
      color="neutral"
      variant="outline"
      size="sm"
      @click="openModal()"
    />
    <BusinessAreaModal v-model:open="isModalOpen" :area="renamed" @saved="emit('saved')" />
  </nav>
</template>
