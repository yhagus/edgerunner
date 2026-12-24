<script setup lang="ts">
definePageMeta({
  permission: 'qa_assets:read',
  navigation: { section: 'project', label: 'QA Assets', icon: 'i-lucide-flask-conical', order: 30 },
})

/** The address holds the whole state, see `qaAssetLink`. Scenarios are a page in `qa-assets/`. */
const route = useRoute()
const areAssetsOpen = computed(() => route.name === 'projects-projectId-qa-assets')
const view = computed(() => qaAssetViewOf(route.query))

const isHistory = computed(() => view.value.view === 'commits' || view.value.view === 'commit')

/** Another commit or history is another component. The files keep their tree when the path changes. */
const viewKey = computed(() => {
  const { ref: gitRef, commit, path } = route.query
  return JSON.stringify(isHistory.value ? [view.value.view, commit, path] : ['files', gitRef])
})
</script>

<template>
  <div v-if="areAssetsOpen" class="flex flex-1 flex-col gap-4" :class="{ 'min-h-0': !isHistory }">
    <QaAssetHeader :view="view" />
    <QaAssetCommits v-if="view.view === 'commits'" :key="viewKey" :view="view" />
    <QaAssetCommit v-else-if="view.view === 'commit'" :key="viewKey" :view="view" />
    <QaAssetFiles v-else :key="viewKey" :view="view" />
  </div>
  <NuxtPage v-else />
</template>
