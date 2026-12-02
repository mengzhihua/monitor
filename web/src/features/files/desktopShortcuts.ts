import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

export interface DesktopShortcut {
  nodeID: string
  hostname: string
  path: string[]
}

export function shortcutKey(item: DesktopShortcut) {
  return JSON.stringify([item.nodeID, item.path])
}

function load(key: string): DesktopShortcut[] {
  const stored: unknown = JSON.parse(localStorage.getItem(key) ?? '[]')
  if (!Array.isArray(stored)) return []
  return stored.filter(item => item && typeof item.nodeID === 'string' && typeof item.hostname === 'string'
    && Array.isArray(item.path) && item.path.every((part: unknown) => typeof part === 'string'))
}

export function useDesktopShortcuts(account: () => string) {
  const shortcuts = ref<DesktopShortcut[]>([])
  const key = computed(() => 'monitor.files.shortcuts.' + account())
  function reload() {
    try { shortcuts.value = load(key.value) } catch { shortcuts.value = [] }
  }
  function changed(event: StorageEvent) {
    if (event.storageArea === localStorage && (event.key === key.value || event.key === null)) reload()
  }
  watch(key, reload, { immediate: true })
  onMounted(() => window.addEventListener('storage', changed))
  onBeforeUnmount(() => window.removeEventListener('storage', changed))
  function save(item: DesktopShortcut, pinned: boolean) {
    try {
      const next = load(key.value).filter(existing => shortcutKey(existing) !== shortcutKey(item))
      if (pinned) next.push(item)
      localStorage.setItem(key.value, JSON.stringify(next))
      shortcuts.value = next
      return true
    } catch { return false }
  }
  return { shortcuts, save }
}
