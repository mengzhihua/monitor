import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { DesktopApplication } from '../workspace/contracts'

const defaults = ['containers', 'storage', 'resources', 'downloads', 'backups', 'shares', 'photos', 'media']
export const appKey = (id: string): `nas:${string}` => `nas:${id}`
export const appIcon = (id: string) => id.startsWith('appui-') ? 'plugins' : id

// Store only ids. The active catalog decides which apps can be displayed or opened.
export function useDesktopApps(account: () => string, apps: () => DesktopApplication[]) {
  const storageKey = computed(() => 'monitor.desktop.apps.' + account())
  const pins = ref<string[]>([])
  const error = ref('')
  function read() {
    const data: unknown = JSON.parse(localStorage.getItem(storageKey.value) || 'null')
    return Array.isArray(data) ? [...new Set(data.filter((id): id is string => typeof id === 'string'))] : defaults
  }
  function load() {
    error.value = ''
    try { pins.value = read() }
    catch { pins.value = defaults }
  }
  const byKey = computed(() => new Map(apps().map(app => [appKey(app.id), app])))
  const pinned = computed(() => pins.value.flatMap(id => byKey.value.get(appKey(id)) ?? []))
  function toggle(id: string) {
    if (!byKey.value.has(appKey(id))) return
    const remove = pins.value.includes(id)
    const next = pins.value.filter(value => value !== id)
    if (!remove) next.push(id)
    pins.value = next
    try {
      localStorage.setItem(storageKey.value, JSON.stringify(next))
      error.value = ''
    } catch { error.value = '浏览器无法保存，应用固定设置仅在当前页面生效。' }
  }
  function changed(event: StorageEvent) {
    if (event.key === storageKey.value || event.key === null) load()
  }
  watch(storageKey, load, { immediate: true })
  onMounted(() => window.addEventListener('storage', changed))
  onBeforeUnmount(() => window.removeEventListener('storage', changed))
  return { byKey, pins, pinned, toggle, error }
}
