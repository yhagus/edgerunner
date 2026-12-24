<script lang="ts">
export interface FileTreeNode {
  path: string
  name: string
  /** directory, file, symlink or submodule. */
  kind: string
  /** Of a directory. Empty until its content is loaded. */
  children?: FileTreeNode[]
  /** Shown below the children, such as that some are missing. */
  note?: string
}
</script>

<script setup lang="ts">
import type { TreeItem } from '@nuxt/ui'

/**
 * A tree of files that renders only the rows in sight. Needs a height, from a
 * flex parent for example. The parent loads directories when `expanded` changes.
 */
const props = defineProps<{ label: string; nodes: FileTreeNode[]; selectedPath?: string }>()
/** Paths of the open directories. */
const expanded = defineModel<string[]>('expanded', { required: true })
const emit = defineEmits<{ select: [node: FileTreeNode] }>()

type Row = TreeItem & { path: string; children?: Row[] }

const rowHeight = 28
const icons: Record<string, string> = {
  symlink: 'i-lucide-file-symlink',
  submodule: 'i-lucide-folder-git-2',
}

const tree = useTemplateRef('tree')
const rows = computed(() => props.nodes.map(rowOf))
const selectedRow = computed(() => ({ path: props.selectedPath ?? '' }))

function rowOf(node: FileTreeNode): Row {
  const { path, name, kind, children, note } = node
  if (!children) {
    const icon = icons[kind] ?? 'i-lucide-file'
    return { path, label: name, icon, onSelect: () => emit('select', node) }
  }
  const noteRow: Row = { path: `${path}/`, label: note, disabled: true, class: 'italic' }
  return {
    path,
    label: name,
    icon: expanded.value.includes(path) ? 'i-lucide-folder-open' : 'i-lucide-folder',
    children: [...children.map(rowOf), ...(note ? [noteRow] : [])],
    onSelect: (event) => {
      event.preventDefault()
      // A click also toggles the directory, but the Enter key only selects it.
      if (event.detail.originalEvent instanceof KeyboardEvent) toggle(path)
    },
  }
}

function toggle(path: string) {
  expanded.value = expanded.value.includes(path)
    ? expanded.value.filter((other) => other !== path)
    : [...expanded.value, path]
}

/** The paths of all rows that are not inside a closed directory, from the top. */
function openPaths(among: Row[]): string[] {
  return among.flatMap(({ path, children }) => [
    path,
    ...(children && expanded.value.includes(path) ? openPaths(children) : []),
  ])
}

const selectedIndex = computed(() =>
  props.selectedPath ? openPaths(rows.value).indexOf(props.selectedPath) : -1,
)
const isSelectedShown = computed(() => selectedIndex.value >= 0)

/** Brings the selected file into sight once its directories have loaded. */
watch(
  [() => props.selectedPath, isSelectedShown],
  () => {
    const element: unknown = tree.value?.$el
    if (!isSelectedShown.value || !(element instanceof HTMLElement)) return
    const top = selectedIndex.value * rowHeight
    const isInSight =
      top >= element.scrollTop && top + rowHeight <= element.scrollTop + element.clientHeight
    if (!isInSight) element.scrollTop = top - element.clientHeight / 2
  },
  { flush: 'post', immediate: true },
)
</script>

<template>
  <UTree
    ref="tree"
    v-model:expanded="expanded"
    :aria-label="label"
    :items="rows"
    :model-value="selectedRow"
    :get-key="({ path }) => path"
    :virtualize="{ estimateSize: rowHeight }"
    size="sm"
    color="neutral"
    class="min-h-0 flex-1"
  >
    <template #item-trailing="{ item, expanded: isExpanded }">
      <UIcon
        v-if="item.children"
        name="i-lucide-chevron-down"
        class="size-4 shrink-0 text-dimmed transition-transform motion-reduce:transition-none"
        :class="{ 'rotate-180': isExpanded }"
      />
    </template>
  </UTree>
</template>
