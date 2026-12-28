<script setup lang="ts">
import { useElementSize, useLocalStorage, useMediaQuery } from '@vueuse/core'
import { useExplorerNavigation } from '~/composables/useExplorerNavigation'

const route = useRoute()
const { can } = useProjectPermissions()
const project = useProject()
const projectId = project.value.id
const sections = useNavigation('project')
const current = computed(() =>
  sections.value.find((item) => route.matched.some((record) => record.name === item.to.name)),
)
const chatRoute = 'projects-projectId-chat'
const inChat = computed(() => current.value?.to.name === chatRoute)
const mayStart = computed(() => can('chat_threads:create') && can('chat_threads:prompt'))
const drawer = ref(false)
const { expanded, docked, toggle } = useExplorerNavigation()
const { width: available } = useElementSize(useTemplateRef('workArea'))
const wide = useMediaQuery('(min-width: 80rem)')
const showExplorer = computed(() => can('tracked_repositories:read') && !expanded.value)

const projectLinks = computed(() =>
  sections.value.map((item) => ({
    ...item,
    active: item === current.value,
    ...(item.to.name === chatRoute &&
      mayStart.value && {
        label: 'New chat',
        icon: 'i-lucide-plus',
        active: inChat.value && !route.params.threadId,
        onSelect: () => {
          drawer.value = false
        },
      }),
  })),
)
const sidebar = useLocalStorage('project-sidebar', true)
const history = can('chat_threads:read') ? provideChatThreadList() : undefined
const formOpen = ref(false)

async function handleCreated(thread: ChatThread) {
  history?.updateThread(thread)
  await navigateTo(chatThreadLink(projectId, thread.id))
}
</script>

<template>
  <UDashboardSidebar
    id="project"
    v-model:open="drawer"
    :default-size="17"
    :class="{ 'lg:hidden': !sidebar }"
    :ui="{
      root: 'bg-muted/70',
      header: 'h-14 px-3',
      body: 'px-3 gap-5',
      footer: 'px-3',
      content: 'max-w-xs',
    }"
  >
    <template #header>
      <UButton
        to="/projects"
        icon="i-lucide-arrow-left"
        label="Projects"
        color="neutral"
        variant="ghost"
      />
      <UButton
        class="ms-auto hidden lg:flex"
        icon="i-lucide-panel-left-close"
        aria-label="Hide sidebar"
        color="neutral"
        variant="ghost"
        @click="sidebar = false"
      />
    </template>
    <UNavigationMenu
      aria-label="Project"
      :items="projectLinks"
      orientation="vertical"
      color="neutral"
    />
    <ChatThreadList
      v-if="history"
      :threads="history.threads.value"
      :error="history.error.value"
      :open-id="route.params.threadId ? String(route.params.threadId) : undefined"
      :has-older="Boolean(history.nextPageToken.value)"
      :load-older="history.loadOlder"
      @retry="history.refresh()"
    />
    <template #footer><UserMenu /></template>
  </UDashboardSidebar>

  <div ref="workArea" class="flex min-w-0 flex-1">
    <div class="flex min-w-0 flex-1 flex-col">
      <header class="flex h-14 shrink-0 items-center gap-2 px-3 sm:px-5">
        <UDashboardSidebarToggle />
        <UButton
          v-if="!sidebar"
          class="hidden lg:flex"
          icon="i-lucide-panel-left-open"
          aria-label="Show sidebar"
          color="neutral"
          variant="ghost"
          @click="sidebar = true"
        />
        <h1 class="truncate text-sm font-medium text-highlighted">{{ project.name }}</h1>
        <template v-if="current && !inChat">
          <UIcon name="i-lucide-chevron-right" class="size-4 shrink-0 text-dimmed" />
          <span class="shrink-0 text-sm text-muted">{{ current.label }}</span>
        </template>
        <div class="ms-auto flex shrink-0 items-center gap-1">
          <UTooltip v-if="inChat && can('chat_threads:create')" text="Create a named chat">
            <UButton
              icon="i-lucide-square-pen"
              aria-label="New Chat Thread"
              color="neutral"
              variant="ghost"
              @click="formOpen = true"
            />
          </UTooltip>
          <UButton
            v-if="showExplorer && !docked"
            icon="i-lucide-folder-code"
            aria-label="Explorer"
            title="Explorer"
            color="neutral"
            variant="ghost"
            @click="toggle(true)"
          />
          <ChangelogButton />
        </div>
      </header>
      <p
        v-if="project.access.relationship === 'administrator'"
        class="shrink-0 px-4 pb-3 text-xs wrap-anywhere text-muted sm:px-6"
      >
        You can only read this Project, as an administrator outside it.
        {{ projectOwnerLabel(project) }}
      </p>
      <ProjectOwnershipNotice class="shrink-0" />
      <main
        id="content"
        tabindex="-1"
        class="flex min-h-0 flex-1 flex-col outline-none"
        :class="inChat ? '' : 'gap-4 overflow-y-auto p-4 sm:p-6 sm:pt-3'"
      >
        <slot />
      </main>
      <ChatThreadForm
        v-if="inChat && can('chat_threads:create')"
        v-model:open="formOpen"
        @created="handleCreated"
      />
    </div>
    <template v-if="showExplorer">
      <RepositoryExplorerDock v-if="wide && docked" :available="available" @close="toggle(false)" />
      <USlideover
        v-else-if="!wide"
        title="Explorer"
        :open="docked"
        :ui="{ content: 'max-w-2xl p-3' }"
        @update:open="toggle"
      >
        <template #content>
          <RepositoryExplorerPanel docked @close="toggle(false)" />
        </template>
      </USlideover>
    </template>
  </div>
</template>
