import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { DesktopShortcut } from './desktopShortcuts'
import { shortcutKey } from './desktopShortcuts'

function load(key: string): DesktopShortcut[] {
  const stored: unknown = JSON.parse(localStorage.getItem(key) ?? '[]')
  if (!Array.isArray(stored)) return []
  return stored.filter(item => item && typeof item.nodeID === 'string' && typeof item.hostname === 'string'
    && Array.isArray(item.path) && item.path.every((part: unknown) => typeof part === 'string'))
}

export function useFileFavorites(account: () => string) {
  const favorites = ref<DesktopShortcut[]>([])
  const key = computed(() => 'monitor.files.favorites.' + account())
  function reload() {
    try { favorites.value = load(key.value) } catch { favorites.value = [] }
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
      if (pinned) next.unshift(item)
      localStorage.setItem(key.value, JSON.stringify(next.slice(0, 50)))
      favorites.value = next.slice(0, 50)
      return true
    } catch { return false }
  }
  function has(item: DesktopShortcut | null) {
    return !!item && favorites.value.some(existing => shortcutKey(existing) === shortcutKey(item))
  }
  return { favorites, save, has }
}
