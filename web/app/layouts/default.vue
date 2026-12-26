<template>
  <UDashboardGroup
    storage="local"
    unit="rem"
    :style="{ viewTransitionName: $route.meta.projectWorkspace ? 'project' : 'dashboard' }"
  >
    <a
      href="#content"
      class="sr-only focus:not-sr-only focus:fixed focus:start-2 focus:top-2 focus:z-50 focus:rounded focus:bg-default focus:px-3 focus:py-2 focus:ring focus:ring-primary"
    >
      Skip to content
    </a>
    <slot v-if="$route.meta.projectWorkspace" />
    <template v-else>
      <AppSidebar />
      <main id="content" tabindex="-1" class="flex min-w-0 flex-1 outline-none">
        <slot />
      </main>
    </template>
  </UDashboardGroup>
</template>
