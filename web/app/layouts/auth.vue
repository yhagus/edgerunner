<template>
  <main class="flex min-h-svh items-center justify-center bg-muted p-4">
    <div class="w-full max-w-sm">
      <AppLogo class="mb-4 justify-center text-lg" />
      <UCard>
        <slot />
      </UCard>
    </div>
  </main>
</template>
