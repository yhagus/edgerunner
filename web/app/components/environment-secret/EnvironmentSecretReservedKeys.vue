<script setup lang="ts">
/** Lists on request the key names that an Environment Secret cannot have. */
</script>

<template>
  <UCollapsible>
    <UButton
      label="Names that are not allowed"
      trailing-icon="i-lucide-chevron-down"
      color="neutral"
      variant="link"
      class="group -ml-2.5"
      :ui="{ trailingIcon: 'group-data-[state=open]:rotate-180' }"
    />
    <template #content>
      <div class="space-y-3 rounded-md bg-muted p-3 text-xs text-muted">
        <p>The platform and the test process use these themselves.</p>
        <div>
          <p class="font-medium text-default">Anything starting with</p>
          <ul role="list" class="flex flex-wrap gap-x-3 gap-y-1 font-mono">
            <li v-for="prefix in reservedKeyPrefixes" :key="prefix">{{ prefix }}</li>
          </ul>
        </div>
        <div>
          <p class="font-medium text-default">Exactly</p>
          <ul role="list" class="flex flex-wrap gap-x-3 gap-y-1 font-mono">
            <li v-for="name in reservedKeyNames" :key="name">{{ name }}</li>
          </ul>
        </div>
      </div>
    </template>
  </UCollapsible>
</template>
