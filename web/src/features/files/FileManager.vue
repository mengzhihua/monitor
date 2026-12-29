<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { hardwareSearch, memoryDetails, memorySize, topology } from '../../hardware'
import type { DesktopCatalog } from '../workspace/contracts'
import FileDesktop from './FileDesktop.vue'
import type { Sample } from './analysis'
import { bytes as storageBytes } from '../../size'
import DownloadManifest from './DownloadManifest.vue'
import { compareHostFile, downloadSize, type HostChunk } from './download'
import { useFileDownload, type DownloadSource } from './useFileDownload'
import { chunkSize, maxTransfer } from './transferLimits'
import { uploadHostFile } from './upload'
import AppIcon from '../../components/AppIcon.vue'
import { hubApi } from '../../api/hub/client'
import type { NodeInfo } from '../../api/hub/types'
import { auth } from '../../api/auth'
import { ApiError, send } from '../../api/transport'
import { disconnected, fileMessage } from './fileErrors'
import { hostID } from './transfers'

import { shortcutKey, useDesktopShortcuts, type DesktopShortcut } from './desktopShortcuts'
import { useFileFavorites } from './favorites'

const props = defineProps<{ catalog: DesktopCatalog; account: string; accountCheck?: 'pending' | 'failed'; httpMode: boolean; startAnalysis?: boolean }>()
const { shortcuts, save } = useDesktopShortcuts(() => props.account)
const { favorites, save: saveFavorite, has: isFavorite } = useFileFavorites(() => props.account)
const emit = defineEmits<{ close: []; sessionChanged: [] }>()
type Entry = { name: string; kind: 'folder' | 'file' | 'other'; size: number; modified: number; mode?: string }
type DirectoryWindow = { items: Entry[]; batch: number; batches: number; count: number; skipped: number; partial?: boolean }
type SearchHit = Entry & { path: string }
type TrashItem = Entry & { id: string; original: string; deleted: number }
type Usage = { free: number; total: number }
type FileStat = Entry & { path: string; files?: number }
type Place = {
  batch?: number
  node: NodeInfo | null
  path: string[]
  filter: string
  hostStatus: 'all' | 'live' | 'attention'
  typeFilter: 'all' | 'folder' | 'image' | 'doc' | 'archive'
  page: number
  trash: boolean
  deep: boolean
}
function newPlace(node: NodeInfo | null, path: string[], trash = false): Place {
  return { node, path, filter: '', hostStatus: 'all', typeFilter: 'all', page: 1, trash, deep: false }
}
const places = ref<Place[]>([newPlace(null, [])])
const index = ref(0)
const place = computed(() => places.value[index.value]!)
// A failed request keeps its share target until it opens or the user navigates elsewhere.
let pendingShare: { nodeID: string; path: string[]; pick: string; sample?: Sample } | undefined
let pendingSavedName: string | undefined
const fileApps = computed(() => props.catalog.apps.filter(app => ['containers', 'storage', 'shares'].includes(app.id)))
const nodes = ref<NodeInfo[]>([])
const recent = ref<{ nodeID: string; path: string[] }[]>([])
const recentHosts = computed(() => recent.value.flatMap(({ nodeID, path }) => {
  const node = nodes.value.find(n => n.id === nodeID)
  return node ? [{ node, path }] : []
}))
const inventoryError = ref('')
const loadingNodes = ref(false)
let inventoryRequest: AbortController | undefined
let inventoryTimer: number
let lastInventory = 0

async function loadNodes() {
  inventoryRequest?.abort()
  const request = new AbortController()
  inventoryRequest = request
  lastInventory = Date.now()
  loadingNodes.value = true
  inventoryError.value = ''
  try {
    const result = await hubApi.nodes(request.signal)
    if (!request.signal.aborted) {
      nodes.value = result.nodes
      return result.nodes
    }
  } catch (reason) {
    if (!request.signal.aborted) inventoryError.value = fileMessage(reason)
  } finally {
    if (!request.signal.aborted) loadingNodes.value = false
  }
}

function rememberDirectory(nodeID: string, path: string[]) {
  const existing = recent.value.filter(r => r.nodeID !== nodeID || r.path.join('/') !== path.join('/'))
  recent.value = [{ nodeID, path: [...path] }, ...existing].slice(0, 20)
}
const files = ref<Entry[]>([])
const listingWindow = shallowRef<DirectoryWindow>()
const hits = ref<SearchHit[]>([])
const hitQuery = ref('')
const trashItems = ref<TrashItem[]>([])
const usage = ref<Usage>()
const inspected = ref<FileStat>()
const picked = ref(new Set<string>())
let rangeAnchor = ''
const deleteTargets = ref<string[]>([])
const layout = ref<'grid' | 'list'>(
  sessionStorage.getItem('monitor.files.layout') === 'list' ? 'list' : 'grid',
)
const icons = ref(sessionStorage.getItem('monitor.files.icons') === 'small' ? 'small' : 'large')
const notice = ref('')
const folderChanged = ref(false)
function markCopied(destination: string, directory: string) {
  const node = place.value.node
  if (node && !place.value.trash && hostID(node) === destination && filePath() === directory) folderChanged.value = true
}
type FileClipboard = {
  op: 'copy' | 'cut'
  node: string
  hostname: string
  paths: string[]
  copiedByDestination: Map<string, number>
  pasting: boolean
}
const clip = ref<FileClipboard | null>(null)
let clipboardLifetime = new AbortController()
const sameHost = computed(() => !!place.value.node && clip.value?.node === hostID(place.value.node))
const canPaste = computed(() => !!place.value.node && !place.value.trash && (sameHost.value || clip.value?.op === 'copy'))
const clipboardHint = computed(() => {
  const source = clip.value
  if (!source) return ''
  if (source.pasting) return '正在等待主机确认粘贴结果'
  const copied = sameHost.value && source.copiedByDestination.get(filePath())
  if (copied) return `本目录已复制 ${copied}/${source.paths.length} 项，再次粘贴可继续`
  const label = source.op === 'cut' ? '已剪切' : '已复制'
  const destination = sameHost.value ? '打开目标目录后粘贴' : source.op === 'copy'
    ? '进入目标主机的目录后粘贴' : '剪切仅限同一主机'
  return `${label}「${source.hostname}」的 ${source.paths.length} 项，${destination}`
})
const copyValue = ref('')
const copyInput = ref<HTMLInputElement>()
const manualCopy = ref(false)
const desktop = ref<InstanceType<typeof FileDesktop>>()
defineExpose({ canLeave: () => desktop.value?.canLeave() !== false })
const details = ref(false)
const error = ref('')
const busy = ref(false)
const uploader = ref<HTMLInputElement>()
const dialog = ref<HTMLDialogElement>()
const windowDialog = ref<HTMLDialogElement>()
const pane = ref<HTMLElement>()
const dialogTitles = {
  mkdir: '新建文件夹', mkfile: '新建文件', rename: '重命名', uploadAs: '换名上传',
  delete: '删除项目', share: '分享', copyPath: '复制路径', replaceDownload: '替换下载任务',
  purge: '永久删除', emptyTrash: '清空回收站',
}
const mode = ref<keyof typeof dialogTitles | 'preview'>('mkdir')
const copyDialog = computed(() => mode.value === 'share' || mode.value === 'copyPath')
const name = ref('')
const nameError = ref('')
const nameInput = ref<HTMLInputElement>()
const preview = ref('')
const imageURL = ref('')
const pdfURL = ref('')
const modeDraft = ref('')
const versions = ref<{ id: string; path: string; size: number; created: number; mode?: string }[]>([])
const sortColumns = [
  { key: 'name', label: '名称' }, { key: 'size', label: '大小' },
  { key: 'kind', label: '类型' }, { key: 'time', label: '修改时间' },
] as const
type SortKey = typeof sortColumns[number]['key']
const sort = ref<SortKey>('name')
const sortDesc = ref(false)
const address = ref('')
type Submenu = 'create' | 'more' | 'apps'
const menu = ref<{ x: number; y: number; name: string; submenu?: Submenu } | null>(null)
const dropping = ref(false)
const finePointer = matchMedia('(pointer: fine)').matches
const dragging = shallowRef<{ from: string; paths: string[] }>()
const dragTarget = ref<string>()
const progress = ref<{ label: string; percent: number | null }>()
const uploading = ref(false)
type PausedUpload = {
  remaining: File[]
  total: number
  skipped: number
  reason: string
}
const pausedUpload = shallowRef<PausedUpload>()
const uploadConflict = computed(() => {
  const current = pausedUpload.value?.remaining[0]
  return current && files.value.find(entry => entry.name === current.name)
})
const comparison = ref<'same' | 'different'>()
const canCompare = computed(() => {
  const remote = uploadConflict.value
  const local = pausedUpload.value?.remaining[0]
  return remote?.kind === 'file' && remote.size === local?.size && remote.size <= maxTransfer
})
const readRequest = shallowRef<AbortController>()
const downloads = useFileDownload({
  read: (node, args, signal) => callOn<HostChunk>(node, 'read-chunk', args, signal),
  connected: reconcileConnection,
  foreground: node => busy.value && place.value.node?.id === node.id,
  sent: count => {
    if (busy.value || clip.value) return
    notice.value = count > 1 ? count + ' 个文件已打包，已交给浏览器下载' : '已交给浏览器下载'
  },
})
const { status: download, running: downloading } = downloads
const manifest = ref<InstanceType<typeof DownloadManifest>>()
const replacement = shallowRef<DownloadSource>()
const sourceLabel = computed(() => {
  const source = download.value?.source
  return source ? [source.node.hostname, ...source.path].join(' / ') : ''
})
const atSource = computed(() => {
  const source = download.value?.source
  return source && source.node.id === place.value.node?.id && source.path.join('/') === place.value.path.join('/')
})
const downloadPosition = computed(() => {
  const task = download.value
  return task && task.source.files.length > 1 ? task.ordinal + '/' + task.source.files.length + ' · ' : ''
})
const downloadProgress = computed(() => {
  const task = download.value
  if (task?.state !== 'running') return
  return { label: '正在下载 ' + downloadPosition.value + task.name, percent: task.percent }
})
const meter = computed(() => progress.value ?? downloadProgress.value)
const transferStatus = computed(() => {
  if (meter.value) return meter.value.percent == null ? '排队中' : meter.value.percent + '%'
  if (pausedUpload.value || download.value?.reason) return '待处理'
  return download.value ? '已暂停' : ''
})
const stopping = ref(false)
let controller = new AbortController()
let epoch = 0
const status = (n: NodeInfo) => (n.status === 'live' ? '在线' : n.status === 'stale' ? '数据过期' : '离线')
const matches = (name: string) => name.toLocaleLowerCase().includes(place.value.filter.toLocaleLowerCase())
const hostIndex = computed(() => nodes.value.map(node => ({
  node, text: [node.hostname, node.id, node.os, node.arch, hardwareSearch(node.hardware)].join(' ').toLocaleLowerCase(),
})))
const matched = computed(() => {
  const terms = place.value.filter.toLocaleLowerCase().split(/\s+/).filter(Boolean)
  return hostIndex.value.filter(item => terms.every(term => item.text.includes(term))).map(item => item.node)
})
const hostGroups = computed(() => {
  const count = matched.value.filter(node => node.status === 'live').length
  return [
    { id: 'all', label: '全部', count: matched.value.length },
    { id: 'live', label: '在线', count },
    { id: 'attention', label: '离线或过期', count: matched.value.length - count },
  ] as const
})
const hosts = computed(() => {
  const status = place.value.hostStatus
  return status === 'all' ? matched.value : matched.value.filter(n => (n.status === 'live') === (status === 'live'))
})
watch(() => place.value.filter, () => {
  if (hitQuery.value && !searching()) {
    hits.value = []
    hitQuery.value = ''
    clearSelection()
  }
})
function clearSearch(event: KeyboardEvent) {
  if (event.isComposing || !place.value.filter) return
  event.preventDefault()
  event.stopPropagation()
  place.value.filter = ''
  place.value.page = 1
}
function clearHostFilter() {
  place.value.hostStatus = 'all'
  place.value.filter = ''
}
const extensions = {
  image: ['png', 'jpg', 'jpeg', 'gif', 'webp', 'svg', 'bmp'],
  doc: ['txt', 'md', 'pdf', 'doc', 'docx', 'xls', 'xlsx', 'csv', 'ppt', 'pptx', 'json', 'yaml', 'yml', 'log'],
  archive: ['zip', 'tar', 'gz', 'tgz', '7z', 'rar'],
}
function matchesType(entry: Entry) {
  const type = place.value.typeFilter
  if (type === 'all') return true
  if (type === 'folder') return entry.kind === 'folder'
  const dot = entry.name.lastIndexOf('.')
  return entry.kind === 'file' && dot >= 0 && extensions[type].includes(entry.name.slice(dot + 1).toLowerCase())
}
const isZip = (entry?: Entry | null) => entry?.kind === 'file' && entry.name.toLowerCase().endsWith('.zip')
const nameOrder = new Intl.Collator('zh-CN', { numeric: true })
function kindLabel(entry: Entry) {
  if (entry.kind === 'folder') return '文件夹'
  if (entry.kind === 'other') return '其他'
  const dot = entry.name.lastIndexOf('.')
  return dot >= 0 && dot < entry.name.length - 1 ? entry.name.slice(dot + 1).toUpperCase() : '文件'
}
const listing = computed(() => {
  if (place.value.trash) return trashItems.value
  if (searching()) return hits.value
  return files.value
})
const entries = computed(() =>
  listing.value.filter((f) => (searching() || matches(f.name)) && matchesType(f)).sort((a, b) => {
    if ((a.kind === 'folder') !== (b.kind === 'folder')) return a.kind === 'folder' ? -1 : 1
    let difference = 0
    if (sort.value === 'size') difference = a.size - b.size
    if (sort.value === 'time') difference = a.modified - b.modified
    if (sort.value === 'kind') difference = nameOrder.compare(kindLabel(a), kindLabel(b))
    if (difference) return sortDesc.value ? -difference : difference
    const byName = nameOrder.compare(a.name, b.name)
    const numericSort = sort.value === 'size' || sort.value === 'time'
    return sortDesc.value !== numericSort ? -byName : byName
  }),
)
const selection = computed(() => entries.value.filter((f) => picked.value.has(entryKey(f))))
const menuEntry = computed(() => entries.value.find((f) => entryKey(f) === menu.value?.name) ?? null)
const selected = computed(() => selection.value[0] ?? null)
const selectedBytes = computed(() => selection.value.reduce((sum, f) => sum + (f.kind === 'file' ? f.size : 0), 0))
const when = (f: Entry) => (f.modified ? new Date(f.modified * 1000).toLocaleString() : '')
const pageItems = computed(() => entries.value.slice((place.value.page - 1) * 100, place.value.page * 100))
const bytes = (n: number) =>
  n < 1024 ? n + ' B' : n < 1048576 ? (n / 1024).toFixed(1) + ' KiB' : (n / 1048576).toFixed(1) + ' MiB'
const downloadAmount = computed(() => {
  if (!download.value) return ''
  const { received, size } = download.value
  if (received < size && bytes(received) === bytes(size)) return '还剩 ' + bytes(size - received)
  return bytes(received) + ' / ' + bytes(size)
})
const conflictDescription = computed(() => {
  const remote = uploadConflict.value
  const local = pausedUpload.value?.remaining[0]
  if (!remote || !local) return ''
  if (comparison.value === 'different') return '内容不同，换名可保留两份文件。'
  if (remote.kind !== 'file') return '请换一个名称。'
  if (remote.size !== local.size) return '文件大小不同。'
  return canCompare.value ? `大小均为 ${bytes(remote.size)}，可核对内容。` : ''
})
const title = computed(() => place.value.trash ? '回收站' : place.value.path.at(-1) || place.value.node?.hostname || '我的电脑')
const previewLimit = 8 * 1024 * 1024
const currentShortcut = computed(() => {
  const { node, path } = place.value
  return node ? { nodeID: node.id, hostname: node.hostname, path: [...path] } : null
})
const pinned = computed(() => currentShortcut.value && shortcuts.value.some(item => shortcutKey(item) === shortcutKey(currentShortcut.value!)))
const favoriteHosts = computed(() => favorites.value.flatMap(item => {
  const node = nodes.value.find(n => n.id === item.nodeID)
  return node ? [{ node, path: item.path }] : []
}))
const favoriteTarget = computed(() => {
  const { node, path } = place.value
  if (!node || place.value.trash) return null
  if (selected.value) return { nodeID: node.id, hostname: node.hostname, path: entryPath(selected.value).split('/').filter(Boolean) }
  return { nodeID: node.id, hostname: node.hostname, path: [...path] }
})
const favorite = computed(() => isFavorite(favoriteTarget.value))
const shortcutError = ref('')
function setPinned(item: DesktopShortcut, pin: boolean) {
  shortcutError.value = save(item, pin) ? '' : '无法保存桌面快捷方式，请检查浏览器存储设置'
}
function filePath(child?: string) {
  return [...place.value.path, ...(child ? [child] : [])].join('/') || '.'
}
function searching() {
  return place.value.deep && !!hitQuery.value && place.value.filter.trim() === hitQuery.value
}
function entryPath(entry: Entry) {
  if (searching() && 'path' in entry && (entry as SearchHit).path) return (entry as SearchHit).path
  return filePath(entry.name)
}
function relativeName(full: string) {
  const root = filePath()
  if (root === '.') return full
  return full.startsWith(root + '/') ? full.slice(root.length + 1) : baseName(full)
}
function entryKey(entry: Entry) {
  if (place.value.trash) return (entry as TrashItem).id
  if ('path' in entry && (entry as SearchHit).path) return (entry as SearchHit).path
  return entry.name
}
function entryLabel(entry: Entry) {
  if (place.value.trash) return (entry as TrashItem).original
  if (searching()) return (entry as SearchHit).path
  return entry.name
}
function parentPath(value: string) {
  const index = value.lastIndexOf('/')
  return index < 0 ? '.' : value.slice(0, index)
}
function baseName(value: string) {
  const index = value.lastIndexOf('/')
  return index < 0 ? value : value.slice(index + 1)
}
// A retry can reach a reconnected Agent before the next inventory poll.
function reconcileConnection(node: NodeInfo) {
  if (!node.local && (loadingNodes.value || inventoryError.value ||
    nodes.value.find(n => n.id === node.id)?.status === 'offline')) void loadNodes()
}
async function callOn<T>(node: NodeInfo, action: string, args: Record<string, string>, signal: AbortSignal) {
  try {
    const result = await send<T>(
      'POST',
      '/api/v1/files/' + action + '?node=' + encodeURIComponent(node.local ? '' : node.id),
      args,
      signal,
    )
    if (action === 'list' && !signal.aborted) reconcileConnection(node)
    return result
  } catch (reason) {
    if (!node.local && !signal.aborted && disconnected(reason)) void loadNodes()
    throw reason
  }
}
async function call<T>(action: string, args: Record<string, string>, signal = controller.signal) {
  const node = place.value.node!
  const pending = downloads.pendingRead(node)
  if (pending) {
    const current = epoch
    // Don't block navigation on a slow download. Only a listing that actually
    // hit the host's file lock needs another read. Never replay writes.
    if (action === 'list') {
      try { return await callOn<T>(node, action, args, signal) }
      catch (e) {
        if (!(e instanceof ApiError && e.status === 400 && e.detail === '文件操作进行中，请重试')) throw e
      }
    }
    await pending.catch(() => {})
    void auth.token
    if (current !== epoch) throw new DOMException('Canceled', 'AbortError')
  }
  return callOn<T>(node, action, args, signal)
}
function reset() {
  folderChanged.value = false
  endDrag()
  epoch++
  controller.abort()
  controller = new AbortController()
  uploading.value = false
  readRequest.value?.abort()
  readRequest.value = undefined
  comparison.value = undefined
  stopping.value = false
  progress.value = undefined
  notice.value = ''
  clearSelection()
  menu.value = null
  error.value = ''
  busy.value = false
  files.value = []
  listingWindow.value = undefined
  usage.value = undefined
  hits.value = []
  hitQuery.value = ''
  trashItems.value = []
  inspected.value = undefined
  dialog.value?.close()
}
async function refresh() {
  reset()
  const current = epoch
  busy.value = true
  try {
    if (!place.value.node) {
      const inventory = await loadNodes()
      if (current !== epoch || !pendingShare) return
      if (!inventory) {
        error.value = inventoryError.value
        return
      }
      const { nodeID, path } = pendingShare
      const node = inventory.find(item => nodeID === 'local' ? item.local : item.id === nodeID)
      if (!node || node.status === 'offline') {
        error.value = '分享的主机离线或当前账号不可见'
        return
      }
      pushLocation(newPlace(node, path))
      syncLocation()
    }
    if (place.value.trash) {
      trashItems.value = await call<TrashItem[]>('trash-list', { path: '.' })
      files.value = []
      hits.value = []
    } else {
      const focus = pendingSavedName ?? pendingShare?.pick
      const args: Record<string, string> = { path: filePath(), window: '1', batch: String(place.value.batch || 1) }
      if (focus) args.focus = focus
      const list = await call<Entry[] | DirectoryWindow>('list', args)
      if (current !== epoch) return
      listingWindow.value = Array.isArray(list) ? undefined : list
      files.value = Array.isArray(list) ? list : list.items
      place.value.batch = listingWindow.value?.batch
      const query = place.value.filter.trim()
      if (place.value.deep && query) {
        const found = await call<SearchHit[]>('search', { path: filePath(), query })
        if (current !== epoch) return
        if (place.value.filter.trim() === query) {
          hits.value = found
          hitQuery.value = query
        }
      }
    }
    if (current !== epoch) return
    const node = place.value.node
    if (node) {
      void callOn<Usage>(node, 'usage', { path: '.' }, controller.signal).then(result => {
        if (current === epoch) usage.value = result
      }).catch(() => {
        if (current === epoch) usage.value = undefined
      })
    } else usage.value = undefined
    place.value.page = Math.min(place.value.page, Math.max(1, Math.ceil(entries.value.length / 100)))
    rememberDirectory(place.value.node!.id, place.value.path)
    const pick = pendingSavedName ?? pendingShare?.pick
    if (pick) {
      if (pendingShare) {
        place.value.filter = ''
        place.value.typeFilter = 'all'
      }
      const position = entries.value.findIndex(entry => entry.name === pick)
      if (position >= 0) {
        const candidate = entries.value[position]!
        const sample = pendingShare?.sample
        if (sample && (candidate.kind !== 'file' || candidate.size !== sample.size || candidate.modified !== sample.modified)) {
          error.value = '分析后此项目已变化，请核对后再操作'
          return
        }
        selectOne(entryKey(candidate))
        place.value.page = Math.floor(position / 100) + 1
        await nextTick()
        if (current !== epoch) return
        windowDialog.value?.querySelector('.pane .item.chosen')?.scrollIntoView({ block: 'nearest' })
      } else if (pendingSavedName) {
        notice.value = files.value.some(entry => entry.name === pick)
          ? `已保存「${pick}」，当前筛选未显示此项`
          : `已保存「${pick}」，重新读取的目录中未找到此项`
      } else {
        error.value = pendingShare?.sample ? '分析后此文件已移动或删除' : '分享的项目已移动或删除'
        return
      }
    }
    pendingSavedName = undefined
    pendingShare = undefined
  } catch (e) {
    if (current === epoch) {
      const message = fileMessage(e)
      error.value = pendingSavedName ? `已保存「${pendingSavedName}」，读取目录失败：${message}` : message
    }
  } finally {
    if (current === epoch) busy.value = false
  }
}
function pushLocation(next: Place) {
  places.value.splice(index.value + 1, Infinity, next)
  index.value++
}
function changeBatch(batch: number) {
  if (busy.value || pausedUpload.value || !listingWindow.value || batch < 1 || batch > listingWindow.value.batches) return
  place.value.page = 1
  place.value.batch = batch
  place.value.deep = false
  readLocation()
}
function locate(node: NodeInfo, path: string[], file?: Sample | string) {
  if (busy.value || pausedUpload.value) return
  pushLocation(newPlace(node, [...path]))
  const sample = typeof file === 'string' ? undefined : file
  pendingShare = file ? { nodeID: node.id, path, pick: typeof file === 'string' ? file : baseName(file.path), sample } : undefined
  pendingSavedName = undefined
  syncLocation()
  void refresh()
}
function go(node: NodeInfo | null, path: string[] = [], trash = false) {
  if (node?.id === place.value.node?.id && path.join('/') === place.value.path.join('/') && trash === place.value.trash) {
    // Choosing My Computer explicitly cancels a share that's still resolving its host.
    if (!node && pendingShare) readLocation()
    else syncLocation()
    return
  }
  pushLocation(newPlace(node, path, trash))
  readLocation()
  void nextTick(() => {
    if (document.activeElement === document.body && desktop.value?.showingFiles) pane.value?.focus({ preventScroll: true })
  })
}
function openTrash() {
  if (!place.value.node) return
  go(place.value.node, [], true)
}
function closeFiles() {
  downloads.cancel()
  pushLocation(newPlace(null, []))
  readLocation()
}
function syncLocation() {
  address.value = place.value.node ? '/' + place.value.path.join('/') : ''
}
function readLocation() {
  pausedUpload.value = undefined
  pendingSavedName = undefined
  pendingShare = undefined
  syncLocation()
  void refresh()
}
function up() {
  if (!place.value.node) return
  const parentPath = place.value.path.slice(0, -1)
  const parentNode = place.value.path.length ? place.value.node : null
  const previous = places.value[index.value - 1]
  if (previous && previous.node?.id === parentNode?.id && previous.path.join('/') === parentPath.join('/')) {
    // Up is a new visit: Back still returns to the child.
    pushLocation({ ...previous })
    readLocation()
  } else go(parentNode, parentPath)
}
function jump() {
  if (!place.value.node) return
  const input = address.value
  const path = !input || /^[/\\]/.test(input) ? [] : [...place.value.path]
  for (const part of input.split(/[/\\]+/)) {
    if (part === '..') path.pop()
    else if (part && part !== '.') path.push(part)
  }
  if (path.join('/') === place.value.path.join('/')) {
    address.value = '/' + path.join('/')
    return
  }
  go(place.value.node, path)
}
function clearSelection() {
  picked.value.clear()
  rangeAnchor = ''
}
function selectOne(name: string) {
  picked.value = new Set([name])
  rangeAnchor = name
}
function toggle(f: Entry) {
  const key = entryKey(f)
  if (picked.value.delete(key)) {
    if (rangeAnchor === key) rangeAnchor = ''
  } else {
    picked.value.add(key)
    rangeAnchor = key
  }
}
function choose(f: Entry, event: MouseEvent) {
  menu.value = null
  if (event.shiftKey && rangeAnchor) {
    const items = entries.value
    const anchor = items.findIndex(item => entryKey(item) === rangeAnchor)
    if (anchor >= 0) {
      const target = items.findIndex(item => entryKey(item) === entryKey(f))
      const range = items.slice(Math.min(anchor, target), Math.max(anchor, target) + 1)
      picked.value = new Set(range.map(item => entryKey(item)))
      return
    }
  }
  if (event.ctrlKey || event.metaKey) toggle(f)
  else selectOne(entryKey(f))
}
function runMenuAction(action: 'rename' | 'download' | 'unzip') {
  const entry = menuEntry.value
  menu.value = null
  if (!entry) return
  if (action !== 'download') selectOne(entryKey(entry))
  if (action === 'rename') ask('rename')
  else if (action === 'download') requestDownload()
  else void act('unzip', { path: entryPath(entry), dest: parentPath(entryPath(entry)) })
}
const menuPanel = ref<HTMLDivElement>()
const appsButton = ref<HTMLButtonElement>()
function toggleFolderApps() {
  if (menu.value?.submenu === 'apps') return backFromMenu()
  const rect = appsButton.value?.getBoundingClientRect()
  if (!rect || busy.value || !place.value.node?.local || place.value.trash) return
  menu.value = { x: rect.left, y: rect.bottom + 4, name: '' }
  void positionMenu('apps')
}
function folderApp(id: 'backups' | 'downloads' | 'containers', path: string) {
  const node = place.value.node
  if (!node || place.value.trash || busy.value || (!node.local && id !== 'backups')) return
  menu.value = null
  desktop.value?.openApp(id, { path, remote: node.local ? undefined : { id: node.id, hostname: node.hostname } })
}
function openFolderTool(id: string) {
  if (id === 'containers') return folderApp(id, filePath())
  menu.value = null
  desktop.value?.openApp(id)
}
function dismissOutsideMenu(event: PointerEvent) {
  if (menu.value?.submenu === 'apps' && appsButton.value?.contains(event.target as Node)) return
  if (menu.value && !menuPanel.value?.contains(event.target as Node)) menu.value = null
}
async function showMenu(event: MouseEvent, f?: Entry) {
  event.preventDefault()
  if (!place.value.node || place.value.trash) return
  if (f && !picked.value.has(entryKey(f))) selectOne(entryKey(f))
  menu.value = { x: event.clientX, y: event.clientY, name: f?.name || '' }
  await positionMenu()
}
async function positionMenu(submenu?: Submenu) {
  if (!menu.value) return
  const previous = menu.value.submenu
  menu.value.submenu = submenu
  await nextTick()
  if (!menu.value || !menuPanel.value) return
  const selector = previous && !submenu ? '[data-submenu="' + previous + '"]' : 'button:enabled'
  const button = menuPanel.value.querySelector<HTMLButtonElement>(selector)
  button?.focus({ preventScroll: true })
  menuPanel.value.scrollTop = button && button.offsetTop + button.offsetHeight > menuPanel.value.clientHeight ? button.offsetTop : 0
  const bounds = menuPanel.value.getBoundingClientRect()
  menu.value.x = Math.max(8, Math.min(menu.value.x, document.documentElement.clientWidth - bounds.width - 8))
  menu.value.y = Math.max(8, Math.min(menu.value.y, window.innerHeight - bounds.height - 8))
}
function backFromMenu() {
  if (menu.value?.submenu === 'apps') {
    menu.value = null
    appsButton.value?.focus({ preventScroll: true })
  } else if (menu.value?.submenu) void positionMenu()
  else {
    menuPanel.value?.closest<HTMLElement>('.pane')?.focus({ preventScroll: true })
    menu.value = null
  }
}
function onClipboardKey(event: KeyboardEvent) {
  if (event.defaultPrevented || props.accountCheck || !desktop.value?.showingFiles || menu.value ||
      !(event.target instanceof HTMLElement) || event.target.closest('dialog') !== windowDialog.value ||
      event.target.closest('input,textarea,select,[contenteditable]')) return
  if ((event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && !event.repeat &&
      place.value.node && !place.value.trash && !busy.value && !window.getSelection()?.toString()) {
    const key = event.key.toLowerCase()
    if ((key === 'c' || key === 'x') && selection.value.length) {
      event.preventDefault()
      remember(key === 'c' ? 'copy' : 'cut')
      return
    }
    if (key === 'v' && canPaste.value) {
      event.preventDefault()
      void paste()
      return
    }
  }
}
function onPaneKey(event: KeyboardEvent) {
  const tag = (event.target as HTMLElement).tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
  if (event.key === 'Backspace') {
    event.preventDefault()
    up()
  } else if (event.key === 'Delete' && selection.value.length) {
    event.preventDefault()
    ask('delete')
  } else if (event.key === 'F2' && selection.value.length === 1) {
    event.preventDefault()
    ask('rename')
  } else if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'a' && place.value.node) {
    event.preventDefault()
    selectPage()
  }
}
function order(key: SortKey) {
  sortDesc.value = sort.value === key ? !sortDesc.value : key === 'size' || key === 'time'
  sort.value = key
  place.value.page = 1
}
function selectPage() {
  for (const item of pageItems.value) picked.value.add(entryKey(item))
  rangeAnchor = pageItems.value[0] ? entryKey(pageItems.value[0]) : ''
}
function nodeKey() {
  if (!place.value.node) return ''
  return place.value.node.local ? 'local' : place.value.node.id
}
function remember(op: 'copy' | 'cut') {
  if (!selection.value.length || !place.value.node) return
  clip.value = {
    op, node: hostID(place.value.node), hostname: place.value.node.hostname,
    paths: selection.value.map(entryPath), copiedByDestination: new Map(), pasting: false,
  }
  notice.value = ''
  menu.value = null
}
const otherHosts = computed(() => !!place.value.node && nodes.value.some(n => n.id !== place.value.node?.id && !n.replica))
function endDrag() {
  dragging.value = undefined
  dragTarget.value = undefined
  dropping.value = false
}
function startDrag(event: DragEvent, entry: Entry) {
  const node = place.value.node
  if (!event.dataTransfer || !node || node.replica || place.value.trash || busy.value) return event.preventDefault()
  // Paths stay inside this window. A drag from another page or the OS
  // cannot select content or authorize a transfer by supplying a payload.
  event.dataTransfer.clearData()
  event.dataTransfer.setData('application/x-monitor-selection', 'copy')
  event.dataTransfer.effectAllowed = 'copy'
  const paths = picked.value.has(entryKey(entry)) ? selection.value.map(entryPath) : [entryPath(entry)]
  dragging.value = { from: hostID(node), paths }
}
function dragOverHost(event: DragEvent, node: NodeInfo) {
  const id = hostID(node)
  const accept = dragging.value && dragging.value.from !== id && !node.replica && node.status !== 'offline'
  dragTarget.value = accept ? id : undefined
  if (event.dataTransfer) event.dataTransfer.dropEffect = accept ? 'copy' : 'none'
}
function dropOnHost(event: DragEvent, node: NodeInfo) {
  const source = dragging.value
  endDrag()
  if (!source || event.dataTransfer?.getData('application/x-monitor-selection') !== 'copy' ||
      source.from === hostID(node) || node.replica || node.status === 'offline' || props.accountCheck || busy.value) return
  desktop.value?.requestCopy({ ...source, to: hostID(node) })
}
function chooseDestination(paths: string[]) {
  if (!place.value.node || busy.value || !paths.length) return
  menu.value = null
  desktop.value?.requestCopy({ from: hostID(place.value.node), paths: [...paths] })
}
function paste() {
  const saved = clip.value
  if (!saved || saved.pasting || !canPaste.value || !place.value.node || busy.value) return
  if (!sameHost.value) {
    desktop.value?.requestCopy({
      from: saved.node, to: hostID(place.value.node), paths: [...saved.paths], directory: filePath(),
    })
    return
  }
  return runBatch(saved.op === 'cut' ? 'move' : 'copy', saved.paths, saved)
}
function selectRemainingDeletes(paths: string[]) {
  const pending = new Set(paths)
  const remaining = entries.value.filter(entry => pending.has(entryPath(entry)))
  const first = remaining[0]
  if (!first) return
  picked.value = new Set(remaining.map(entryKey))
  rangeAnchor = entryKey(first)
  place.value.page = Math.floor(entries.value.indexOf(first) / 100) + 1
}
async function runBatch(action: 'move' | 'copy' | 'delete', paths: string[], saved?: FileClipboard) {
  if (busy.value || !paths.length) return
  const current = epoch
  const dest = filePath()
  let completed = saved?.copiedByDestination.get(dest) ?? 0
  let failure = ''
  // Keep the in-flight paste acknowledgement across navigation. The epoch check
  // still stops the queue before it can dispatch the next item to a new place.
  const signal = saved ? clipboardLifetime.signal : controller.signal
  if (saved) saved.pasting = true
  busy.value = true
  error.value = ''
  try {
    for (; completed < paths.length; completed++) {
      if (current !== epoch) return
      const path = paths[completed]!
      await call(action, action === 'delete' ? { path } : { path, dest }, signal)
    }
  } catch (e) {
    const failed = paths[completed]
    failure = `已完成 ${completed}/${paths.length} 项。「${failed}」：${fileMessage(e)}`
    if (action === 'move' && completed > 0) {
      const moved = paths.slice(0, completed)
      let restored = 0
      for (const path of [...moved].reverse()) {
        const name = baseName(path)
        const movedPath = dest === '.' ? name : dest + '/' + name
        try {
          await call('move', { path: movedPath, dest: parentPath(path) }, signal)
          restored++
        } catch (rollbackError) {
          failure += `；撤回「${path}」失败：${fileMessage(rollbackError)}`
          break
        }
      }
      if (restored === moved.length) {
        completed = 0
        failure = `剪切未完成，已撤回已移动的项目。「${failed}」：${fileMessage(e)}`
      }
    }
  } finally {
    if (saved) saved.pasting = false
    if (saved && clip.value === saved && completed > 0) {
      if (action === 'copy') {
        if (completed === paths.length) saved.copiedByDestination.delete(dest)
        else saved.copiedByDestination.set(dest, completed)
      } else if (completed === paths.length) clip.value = null
      else saved.paths = paths.slice(completed)
    } else if (saved && clip.value === saved && action === 'move' && completed === 0) {
      saved.paths = paths
    }
    if (current === epoch) {
      const listing = refresh()
      const refreshEpoch = epoch
      await listing
      if (failure && epoch === refreshEpoch) {
        if (action === 'delete') selectRemainingDeletes(paths.slice(completed))
        error.value = [failure, error.value].filter(Boolean).join('；')
      }
    }
  }
}
async function pack() {
  if (!selection.value.length) return
  const stamp = new Date().toISOString().slice(0, 16).replace(/[:T]/g, '')
  await act('zip', {
    path: filePath(),
    names: JSON.stringify(selection.value.map((item) => searching() ? relativeName(entryPath(item)) : item.name)),
    name: '归档' + stamp + '.zip',
  })
}
function showCopy(kind: 'share' | 'copyPath', value: string) {
  mode.value = kind
  copyValue.value = value
  manualCopy.value = kind === 'copyPath' || !navigator.clipboard?.writeText
  menu.value = null
  dialog.value?.showModal()
  void nextTick(() => copyInput.value?.select())
}
async function share() {
  const url = new URL(location.href)
  url.searchParams.set('view', 'files')
  url.searchParams.delete('token')
  const key = nodeKey()
  url.searchParams.delete('node')
  url.searchParams.set('fileNode', key)
  const selectedPath = selection.value.length === 1 ? entryPath(selection.value[0]!) : filePath()
  const directory = selection.value.length !== 1 || selection.value[0]?.kind === 'folder'
  url.searchParams.set('file', (selectedPath === '.' ? '' : selectedPath) + (directory ? '/' : ''))
  const current = epoch
  showCopy('share', url.toString())
  if (manualCopy.value) return
  try {
    await navigator.clipboard.writeText(copyValue.value)
    if (current === epoch) notice.value = '已复制分享链接'
  } catch {
    if (current === epoch) manualCopy.value = true
  }
}
function onPaneClick(event: MouseEvent) {
  menu.value = null
  const target = event.target as HTMLElement
  if (target.closest('.item, .menu, .cols, button, input, select, a')) return
  clearSelection()
}
function iconSize(value: 'large' | 'small') {
  icons.value = value
  sessionStorage.setItem('monitor.files.icons', value)
}
async function copyPath(entry?: Entry | null) {
  menu.value = null
  const current = epoch
  const text = entry ? '/' + entryPath(entry).replace(/^\.\//, '') : '/' + place.value.path.join('/')
  const shown = text === '/' ? '/' : text.replace(/\/+$/, '') || '/'
  try {
    await navigator.clipboard.writeText(shown)
    if (current === epoch) notice.value = '已复制路径'
  } catch {
    if (current === epoch && !dialog.value?.open) showCopy('copyPath', shown)
    return
  }
  const message = notice.value
  window.setTimeout(() => {
    if (current === epoch && notice.value === message) notice.value = ''
  }, 2000)
}
function step(delta: number) {
  index.value += delta
  readLocation()
}
function view(value: 'grid' | 'list') {
  layout.value = value
  sessionStorage.setItem('monitor.files.layout', value)
}
function open(f: Entry) {
  selectOne(entryKey(f))
  menu.value = null
  if (place.value.trash) return
  if (searching()) {
    const hit = f as SearchHit
    const parts = hit.path.split('/').filter(Boolean)
    if (f.kind === 'folder') go(place.value.node, parts)
    else {
      const parent = parts.slice(0, -1)
      pushLocation(newPlace(place.value.node, parent))
      pausedUpload.value = undefined
      pendingShare = undefined
      pendingSavedName = f.name
      syncLocation()
      void refresh()
    }
    return
  }
  if (f.kind === 'folder') go(place.value.node, [...place.value.path, f.name])
  else if (f.kind === 'file') void read(f, 'preview')
}
async function restoreSelected() {
  if (!selection.value.length || busy.value) return
  const current = epoch
  busy.value = true
  error.value = ''
  try {
    for (const item of selection.value) await call('trash-restore', { path: '.', id: (item as TrashItem).id })
    if (current === epoch) await refresh()
  } catch (e) {
    if (current === epoch) error.value = fileMessage(e)
  } finally {
    if (current === epoch) busy.value = false
  }
}
async function purgeSelected() {
  if (!selection.value.length) return
  const current = epoch
  busy.value = true
  error.value = ''
  try {
    for (const item of selection.value) await call('trash-purge', { path: '.', id: (item as TrashItem).id })
    if (current === epoch) await refresh()
  } catch (e) {
    if (current === epoch) error.value = fileMessage(e)
  } finally {
    if (current === epoch) busy.value = false
  }
}
async function runSearch() {
  if (!place.value.node || place.value.trash) return
  place.value.deep = true
  place.value.page = 1
  await refresh()
}
function ask(action: Exclude<keyof typeof dialogTitles, 'share' | 'copyPath'>) {
  if (busy.value) return
  nameError.value = ''
  if (action === 'delete') {
    deleteTargets.value = selection.value.map(entryPath)
  }
  mode.value = action
  name.value = ''
  if (action === 'rename') name.value = selected.value?.name || ''
  if (action === 'uploadAs') name.value = pausedUpload.value?.remaining[0]?.name || ''
  dialog.value?.showModal()
  if (action === 'uploadAs') {
    void nextTick(() => {
      const dot = name.value.lastIndexOf('.')
      nameInput.value?.setSelectionRange(0, dot > 0 ? dot : name.value.length)
    })
  }
}
async function act(action: string, args: Record<string, string>, savedName?: string) {
  if (busy.value) return
  const current = epoch
  busy.value = true
  error.value = ''
  try {
    await call(action, args)
    if (current !== epoch) return
    if (savedName) {
      pendingSavedName = savedName
      pendingShare = undefined
    }
    await refresh()
  } catch (e) {
    if (current === epoch) {
      const message = fileMessage(e)
      if (savedName && dialog.value?.open) {
        nameError.value = message
        nameInput.value?.focus()
      } else error.value = message
    }
  } finally {
    if (current === epoch) busy.value = false
  }
}
function submit() {
  if (busy.value || mode.value === 'preview' || copyDialog.value) return
  if (mode.value === 'replaceDownload') {
    void auth.token
    if (replacement.value && download.value?.state === 'paused') downloads.start(replacement.value)
    dialog.value?.close()
    return
  }
  if (mode.value === 'delete') {
    dialog.value?.close()
    void runBatch('delete', deleteTargets.value)
    return
  }
  if (mode.value === 'purge') {
    dialog.value?.close()
    void purgeSelected()
    return
  }
  if (mode.value === 'emptyTrash') {
    dialog.value?.close()
    void act('trash-empty', { path: '.' })
    return
  }
  const n = name.value.trim()
  if (!n || n === '.' || n === '..' || /[\\/:]/.test(n)) {
    nameError.value = '请输入有效的单个名称'
    nameInput.value?.focus()
    return
  }
  nameError.value = ''
  if (mode.value === 'uploadAs') {
    if (files.value.some(entry => entry.name === n)) {
      nameError.value = '当前目录已有同名项目，请换一个名称'
      nameInput.value?.focus()
      return
    }
    dialog.value?.close()
    continueUpload('rename', n)
    return
  }
  if (mode.value === 'rename' && n === selected.value?.name) {
    dialog.value?.close()
    return
  }
  if (mode.value === 'mkfile') {
    void act('upload', { path: filePath(n), data: '' }, n)
    return
  }
  void act(mode.value, { path: mode.value === 'mkdir' ? filePath(n) : entryPath(selected.value!), name: n }, n)
}
async function upload(event: Event) {
  const input = event.target as HTMLInputElement
  const list = [...(input.files || [])]
  input.value = ''
  await uploadFiles(list)
}
async function dropFiles(list: FileList | undefined) {
  dropping.value = false
  await uploadFiles(Array.from(list || []))
}
function stopUpload() {
  stopping.value = true
  if (progress.value) progress.value.label = '正在停止上传…'
  controller.abort()
}
function continueUpload(action: 'retry' | 'skip' | 'rename' | 'overwrite', targetName?: string) {
  // Read session storage before using a queue that belongs to the previous login.
  void auth.token
  const batch = pausedUpload.value
  if (!batch || busy.value) return
  const remaining = batch.remaining.slice()
  if (action === 'skip') remaining.shift()
  if (action === 'rename' && targetName) {
    const original = remaining[0]!
    remaining[0] = new File([original], targetName, { type: original.type, lastModified: original.lastModified })
  }
  void uploadFiles(remaining, batch.total, batch.skipped + Number(action === 'skip'), action === 'overwrite')
}
function uploadSummary(total: number, remaining: number, skipped: number) {
  const completed = total - remaining - skipped
  return `已上传 ${completed}/${total}` + (skipped ? `，已跳过 ${skipped}` : '')
}
async function uploadFiles(list: File[], total = list.length, skipped = 0, overwriteFirst = false) {
  if (!place.value.node || !list.length) return
  if (busy.value) {
    error.value = '请等待当前操作完成后再上传'
    return
  }
  const current = epoch
  const { signal } = controller
  const node = place.value.node.local ? '' : place.value.node.id
  pausedUpload.value = undefined
  busy.value = true
  uploading.value = true
  error.value = ''
  notice.value = ''
  let completed = 0
  let reason = ''
  try {
    const pending = downloads.pendingRead(place.value.node)
    if (pending) {
      await pending.catch(() => {})
      void auth.token
    }
    for (const file of list) {
      if (signal.aborted) break
      const ordinal = total - list.length + completed + 1
      const label = `正在上传 ${ordinal}/${total} · ${file.name}`
      await uploadHostFile(node, filePath(file.name), file, signal, percent => {
        if (current !== epoch || signal.aborted) return
        progress.value = { label: percent == null ? `等待上次上传结束 · ${file.name}` : label, percent }
      }, overwriteFirst && completed === 0)
      // A stop may arrive while the host is acknowledging an already saved file.
      completed++
    }
  } catch (e) {
    if (e !== signal.reason) reason = fileMessage(e)
  }
  if (current !== epoch) return
  if (completed < list.length) {
    pausedUpload.value = { remaining: list.slice(completed), total, skipped, reason }
  } else if (total === 1) {
    pendingSavedName = list[0]!.name
    pendingShare = undefined
  }
  const listing = refresh()
  const refreshEpoch = epoch
  await listing
  if (epoch === refreshEpoch && total > 1 && completed === list.length) {
    notice.value = uploadSummary(total, 0, skipped)
  }
}
function requestDownload() {
  void auth.token
  const { node } = place.value
  const items = selection.value
  if (!node || !items.length || busy.value || downloading.value) return
  const parents = [...new Set(items.map(item => parentPath(entryPath(item))))]
  if (items.some(item => item.kind !== 'file') || parents.length !== 1) {
    void downloadSelectionArchive()
    return
  }
  const files = items.map(({ name, size, modified }) => ({ name, size, modified }))
  try { downloadSize(files) }
  catch (e) { error.value = fileMessage(e); return }
  const sourcePath = parents[0] === '.' ? [] : parents[0]!.split('/')
  const source = { node, path: sourcePath, files }
  notice.value = ''
  error.value = ''
  if (download.value?.state === 'paused') {
    const previous = download.value.source.files
    const names = new Set(previous.map(file => file.name))
    if (atSource.value && files.length === previous.length && files.every(file => names.has(file.name))) {
      downloads.resume()
    } else {
      replacement.value = source
      ask('replaceDownload')
    }
    return
  }
  downloads.start(source)
}
async function downloadSelectionArchive() {
  const { node, path } = place.value
  const items = selection.value
  if (!node || !items.length || busy.value || downloading.value) return
  const current = epoch
  busy.value = true
  error.value = ''
  try {
    const stamp = new Date().toISOString().slice(0, 16).replace(/[:T]/g, '')
    const name = await call<string>('zip', {
      path: filePath(),
      names: JSON.stringify(items.map(item => searching() ? relativeName(entryPath(item)) : item.name)),
      name: '下载' + stamp + '.zip',
    })
    if (current !== epoch) return
    const listed = await call<Entry[]>('list', { path: filePath() })
    if (current !== epoch) return
    files.value = listed
    const archive = listed.find(entry => entry.name === name)
    if (!archive) throw new Error('压缩包已生成，但目录中未找到该文件')
    busy.value = false
    downloads.start({ node, path: [...path], files: [{ name: archive.name, size: archive.size, modified: archive.modified }] })
  } catch (e) {
    if (current === epoch) error.value = fileMessage(e)
  } finally {
    if (current === epoch) busy.value = false
  }
}
function locateDownload() {
  void auth.token
  const source = download.value?.source
  if (source) go(source.node, source.path)
}
function showManifest() {
  void auth.token
  if (download.value) void manifest.value?.open()
}
function diagnoseDownload() {
  void auth.token
  const source = download.value?.source
  if (source) desktop.value?.diagnoseLocation(source.node, source.path)
}
function stopDownload() {
  downloads.cancel()
  notice.value = '已停止下载'
}
function stopRead() {
  readRequest.value?.abort()
  notice.value = '已停止核对'
}
function clearPreview() {
  if (imageURL.value) URL.revokeObjectURL(imageURL.value)
  if (pdfURL.value) URL.revokeObjectURL(pdfURL.value)
  imageURL.value = ''
  pdfURL.value = ''
  preview.value = ''
}
async function read(f: Entry, action: 'preview' | 'compare') {
  void auth.token
  const node = place.value.node
  if (!node || busy.value) return
  if (action === 'preview' && f.size > previewLimit) {
    error.value = '预览上限为 8 MiB，可选择下载'
    return
  }
  const current = epoch
  const compare = action === 'compare' ? new AbortController() : undefined
  readRequest.value = compare
  notice.value = ''
  busy.value = true
  error.value = ''
  try {
    if (compare) {
      const local = pausedUpload.value?.remaining[0]
      if (!local || uploadConflict.value !== f || !canCompare.value) return
      comparison.value = undefined
      const { signal } = compare
      const path = filePath(f.name)
      progress.value = { label: '正在核对 ' + f.name, percent: 0 }
      const same = await compareHostFile(local, {
        signal,
        readChunk: async (offset, revision) => {
          const result = await call<HostChunk>('read-chunk', { path, offset: String(offset), revision }, signal)
          void auth.token
          if (!signal.aborted && offset === 0) reconcileConnection(node)
          return result
        },
        progress: percent => { if (progress.value) progress.value.percent = percent },
      })
      if (current === epoch && !signal.aborted) comparison.value = same ? 'same' : 'different'
      return
    }
    const path = entryPath(f)
    let data: Uint8Array
    if (f.size > chunkSize) {
      const parts: Uint8Array[] = []
      let offset = 0
      let revision = ''
      while (offset < f.size || offset === 0) {
        const chunk = await call<HostChunk>('read-chunk', { path, offset: String(offset), revision })
        revision = chunk.revision
        const bytes = Uint8Array.from(atob(chunk.data), (c) => c.charCodeAt(0))
        parts.push(bytes)
        offset += bytes.length
        if (!bytes.length) break
      }
      data = new Uint8Array(parts.reduce((sum, part) => sum + part.length, 0))
      let cursor = 0
      for (const part of parts) {
        data.set(part, cursor)
        cursor += part.length
      }
    } else {
      const encoded = await call<string>('read', { path })
      data = Uint8Array.from(atob(encoded), (c) => c.charCodeAt(0))
    }
    void auth.token
    if (current !== epoch || selected.value?.name !== f.name) return
    const mime = (
      {
        png: 'image/png',
        jpg: 'image/jpeg',
        jpeg: 'image/jpeg',
        gif: 'image/gif',
        webp: 'image/webp',
        pdf: 'application/pdf',
      } as Record<string, string>
    )[f.name.split('.').pop()!.toLowerCase()]
    const blob = new Blob([data.slice()], { type: mime || 'application/octet-stream' })
    clearPreview()
    if (mime === 'application/pdf') pdfURL.value = URL.createObjectURL(blob)
    else if (mime) imageURL.value = URL.createObjectURL(blob)
    else {
      try {
        preview.value = new TextDecoder('utf-8', { fatal: true }).decode(data)
        if (preview.value.includes('\0')) throw Error()
      } catch {
        preview.value = '此文件可下载到本地查看。'
      }
    }
    mode.value = 'preview'
    dialog.value?.showModal()
  } catch (e) {
    if (current !== epoch) return
    if (!compare?.signal.aborted) error.value = fileMessage(e)
  } finally {
    if (current === epoch) {
      readRequest.value = undefined
      busy.value = false
      progress.value = undefined
    }
  }
}
watch([details, selected, () => place.value.trash], async () => {
  inspected.value = undefined
  versions.value = []
  const entry = selected.value
  modeDraft.value = entry?.mode || ''
  if (!details.value || !entry || !place.value.node || place.value.trash) return
  const current = epoch
  try {
    if (entry.kind === 'folder') {
      const stat = await call<FileStat>('stat', { path: entryPath(entry) })
      if (current === epoch) inspected.value = stat
    } else if (entry.kind === 'file') {
      const list = await call<typeof versions.value>('versions-list', { path: entryPath(entry) })
      if (current === epoch) versions.value = list
    }
  } catch {
    if (current === epoch) {
      inspected.value = undefined
      versions.value = []
    }
  }
})
async function saveMode() {
  const entry = selected.value
  if (!entry || busy.value) return
  await act('chmod', { path: entryPath(entry), mode: modeDraft.value }, entry.name)
}
async function restoreVersion(id: string) {
  const entry = selected.value
  if (busy.value || !entry) return
  await act('versions-restore', { id }, entry.name)
}
const unsubscribe = auth.onChange(() => {
  desktop.value?.resetApplications()
  emit('sessionChanged')
  downloads.cancel()
  replacement.value = undefined
  clipboardLifetime.abort()
  clipboardLifetime = new AbortController()
  clip.value = null
  recent.value = []
  nodes.value = []
  places.value = [newPlace(null, [])]
  index.value = 0
  readLocation()
})
onMounted(() => {
  windowDialog.value?.showModal()
  const params = new URL(location.href).searchParams
  const file = params.get('file')
  if (file !== null) {
    const path = file.split('/').filter(Boolean)
    const pick = file.endsWith('/') ? '' : path.pop() ?? ''
    pendingShare = { nodeID: (params.get('fileNode') ?? params.get('node')) || 'local', path, pick }
    desktop.value?.showFiles()
  } else if (props.startAnalysis) desktop.value?.analyzeLocation()
  void refresh()
  inventoryTimer = window.setInterval(() => {
    const interval = desktop.value?.showingHosts ? 10000 : 30000
    if (!document.hidden && !loadingNodes.value && Date.now() - lastInventory >= interval - 250) void loadNodes()
  }, 5000)
})
onBeforeUnmount(() => {
  unsubscribe()
  downloads.cancel()
  clearInterval(inventoryTimer)
  inventoryRequest?.abort()
  clipboardLifetime.abort()
  epoch++
  controller.abort()
  readRequest.value?.abort()
  clearPreview()
})
</script>

<template>
  <Teleport to="body"
    ><dialog ref="windowDialog" class="explorer" @keydown="onClipboardKey" @pointerdown.capture="dismissOutsideMenu" @cancel.prevent="desktop?.exit()" aria-label="文件管理">
      <p v-if="accountCheck" class="account-check" role="status">
        <template v-if="accountCheck === 'failed'">
          暂时无法验证当前账号，云桌面已暂停。<button @click="emit('sessionChanged')">重新验证</button>
        </template>
        <template v-else>正在确认当前账号及云桌面权限…</template>
      </p>
      <FileDesktop v-show="!accountCheck" ref="desktop" :catalog="catalog" :account="account" :http-mode="httpMode" :nodes="nodes" :recent="recentHosts" :shortcuts="shortcuts" :shortcut-error="shortcutError" @unpin="setPinned($event, false)" :busy="busy || downloading" :inventory-error="inventoryError" :loading="loadingNodes"
        :transfer-status="transferStatus" :account-check="accountCheck" :locate-blocked="busy || !!pausedUpload" @locate="locate"
        @refresh="loadNodes" @copied="markCopied" @navigate="go" @close-files="closeFiles" @exit="$emit('close')">
      <aside class="rail">
        <h1><AppIcon name="files" :size="23" /> 文件管理</h1>
        <p class="group">位置</p>
        <button class="home" :class="{ active: !place.node }" @click="go(null)">
          <AppIcon name="computer" /> 我的电脑
        </button>
        <button
          v-for="n in nodes"
          :key="n.id"
          class="side-host"
          :class="{ active: place.node?.id === n.id && !place.path.length && !place.trash, 'drop-target': dragTarget === hostID(n) }"
          :disabled="n.status === 'offline'"
          @dragover.prevent="dragOverHost($event, n)" @dragleave="dragTarget = undefined" @drop.prevent="dropOnHost($event, n)"
          @click="go(n)"
        >
          <AppIcon name="server" :size="15" />{{ n.hostname }}
        </button>
        <button v-if="place.node" class="side-host" :class="{ active: place.trash }" @click="openTrash">
          <AppIcon name="files" :size="15" />回收站
        </button>
        <template v-if="!place.node || place.node.local">
          <p class="group">本机应用</p>
          <button v-for="app in fileApps" :key="app.id" class="side-host" @click="desktop?.openApp(app.id)">
            <AppIcon :name="app.id" :size="16" />{{ app.label }}
          </button>
        </template>
        <template v-if="recentHosts.length">
          <p class="group">最近</p>
          <button v-for="item in recentHosts" :key="JSON.stringify([item.node.id, item.path])" class="side-host"
            :title="item.node.hostname + ' / ' + item.path.join(' / ')" :disabled="item.node.status === 'offline'" @click="go(item.node, item.path)">
            <AppIcon name="files" :size="15" />{{ item.node.hostname }} / {{ item.path.at(-1) || '根目录' }}
          </button>
        </template>
        <template v-if="favoriteHosts.length">
          <p class="group">收藏</p>
          <button v-for="item in favoriteHosts" :key="JSON.stringify([item.node.id, item.path])" class="side-host"
            :title="item.node.hostname + ' / ' + item.path.join(' / ')" :disabled="item.node.status === 'offline'" @click="go(item.node, item.path)">
            <AppIcon name="files" :size="15" />{{ item.node.hostname }} / {{ item.path.at(-1) || '根目录' }}
          </button>
        </template>
      </aside>
      <div class="browser">
        <header>
          <button :disabled="!index" aria-label="后退" @click="step(-1)"><AppIcon name="arrow-left" /></button
          ><button :disabled="index >= places.length - 1" aria-label="前进" @click="step(1)">
            <AppIcon name="arrow-right" />
          </button>
          <nav aria-label="文件路径">
            <button @click="go(null)">我的电脑</button
            ><template v-if="place.node"
              ><span>›</span><button @click="go(place.node)">{{ place.node.hostname }}</button></template
            ><template v-for="(part, i) in place.path" :key="i"
              ><span>›</span
              ><button @click="go(place.node, place.path.slice(0, i + 1))">{{ part }}</button></template
            >
            <input
              v-if="place.node"
              v-model="address"
              aria-label="地址"
              title="输入主机内的路径，例如 /资料 或 ../归档"
              placeholder="/目录"
              @keydown.enter.prevent="jump"
            />
          </nav>
          <button aria-label="刷新" :disabled="uploading || !!readRequest" @click="refresh()"><AppIcon name="refresh" /></button>
          <label
            ><AppIcon name="search" :size="16" /><input
              v-model="place.filter"
              @input="place.page = 1"
              :placeholder="listingWindow ? '筛选本批，回车搜索子目录' : place.node ? '搜索当前目录' : '搜索主机或硬件'"
              :title="place.node ? undefined : '可组合搜索主机名、系统、处理器和内存，例如 Linux DDR4 3200'"
              @keydown.esc="clearSearch"
              @keydown.enter.prevent="runSearch"
              aria-label="搜索"
          /></label>
        </header>
        <div class="toolbar">
          <div v-if="place.node && !place.trash" class="toolbar-row" role="group" aria-label="目录操作">
            <button :disabled="busy" @click="up">上级</button>
            <button v-if="place.node.local" ref="appsButton" :disabled="busy" :aria-expanded="menu?.submenu === 'apps'"
              @click="toggleFolderApps" @keydown.down.prevent="toggleFolderApps">
              <AppIcon name="grid" :size="16" />目录应用 ▾
            </button>
            <button v-else :disabled="busy" @click="folderApp('backups', filePath())">{{ place.path.length ? '备份此目录' : '主机备份' }}</button>
            <button :disabled="busy" @click="openTrash">回收站</button>
            <button :aria-pressed="place.deep" :disabled="busy" @click="place.deep = !place.deep; place.deep ? runSearch() : refresh()">
              {{ place.deep ? '搜索子目录' : '当前目录' }}
            </button><span class="split" />
            <button :disabled="busy" @click="desktop?.analyzeLocation(place.node, place.path)"><AppIcon name="analysis" :size="16" />分析此目录</button>
            <button :disabled="busy" @click="ask('mkdir')"><AppIcon name="files" />新建文件夹</button
            ><button :disabled="busy" @click="ask('mkfile')">新建文件</button
            ><button :disabled="busy" @click="uploader?.click()"><AppIcon name="save" />上传</button
            ><input ref="uploader" type="file" multiple hidden :disabled="busy" @change="upload" /><span class="split" />
            <button v-if="currentShortcut" :disabled="busy" :aria-pressed="!!pinned" @click="setPinned(currentShortcut, !pinned)">{{ pinned ? '从桌面移除' : '固定到桌面' }}</button>
          </div>
          <div class="toolbar-row" role="group" aria-label="文件操作和视图">
            <template v-if="place.node && place.trash">
              <button :disabled="busy" @click="go(place.node)">返回目录</button>
              <button v-if="selection.length" :disabled="busy" @click="restoreSelected">还原</button>
              <button v-if="selection.length" :disabled="busy" @click="ask('purge')">永久删除</button>
              <button v-if="trashItems.length" :disabled="busy" @click="ask('emptyTrash')">清空回收站</button>
            </template>
            <template v-else-if="place.node">
              <button v-if="selection.length" class="download-action"
                :disabled="busy || downloading"
                :title="selection.some(item => item.kind !== 'file') ? '先在主机上压缩所选项目，再下载生成的 ZIP' : selection.length > 1 ? '打包为一个 ZIP 下载，不在主机上生成文件' : undefined"
                @click="requestDownload"
              >
                <AppIcon name="download" :size="16" />{{ selection.length > 1 || selected?.kind !== 'file' ? '打包下载' : '下载' }}
              </button>
              <button v-if="pageItems.length" :disabled="busy" @click="selectPage">{{ entries.length > 100 ? '全选本页' : '全选' }}</button>
              <button v-if="picked.size" :disabled="busy" @click="clearSelection">清除选择</button>
              <button v-if="selection.length" :disabled="busy" @click="remember('copy')">复制</button>
              <button v-if="selection.length" :disabled="busy" @click="remember('cut')">剪切</button>
              <button v-if="clip && canPaste" :disabled="busy || clip.pasting" @click="paste">{{ sameHost ? '粘贴' : '跨主机粘贴' }}</button>
              <button v-if="selection.length" :disabled="busy" @click="pack">压缩</button>
              <button v-if="selection.length === 1 && isZip(selected)" :disabled="busy" @click="act('unzip', { path: entryPath(selection[0]!), dest: parentPath(entryPath(selection[0]!)) })">解压</button>
              <button :disabled="busy" @click="share">分享</button>
              <button v-if="selection.length" :disabled="busy || selection.length !== 1" @click="ask('rename')">重命名</button>
              <button v-if="selection.length" :disabled="busy" @click="ask('delete')">删除</button>
            </template>
            <template v-else>
              <strong class="host-heading">已注册主机</strong>
              <div class="types host-filters" role="group" aria-label="主机状态">
                <button v-for="group in hostGroups" :key="group.id" :aria-pressed="place.hostStatus === group.id"
                  @click="place.hostStatus = group.id">{{ group.label }} {{ group.count }}</button>
              </div>
            </template>
            <div class="spacer" />
            <div v-if="place.node" class="types" role="group" aria-label="类型">
              <button
                v-for="item in [
                  ['all', '全部'],
                  ['folder', '文件夹'],
                  ['image', '图片'],
                  ['doc', '文档'],
                  ['archive', '压缩包'],
                ] as const"
                :key="item[0]"
                :aria-pressed="place.typeFilter === item[0]"
                @click="place.typeFilter = item[0]; place.page = 1"
              >
                {{ item[1] }}
              </button>
            </div>
            <button v-if="place.node && layout === 'grid'" :aria-pressed="icons === 'large'" @click="iconSize(icons === 'large' ? 'small' : 'large')">
              {{ icons === 'large' ? '大图标' : '小图标' }}
            </button>
            <select v-if="place.node" :value="sort" aria-label="排序" @change="order(($event.target as HTMLSelectElement).value as SortKey)">
              <option v-for="column in sortColumns" :key="column.key" :value="column.key">按{{ column.label }}</option>
            </select>
            <button v-if="place.node" @click="order(sort)" :aria-label="sortDesc ? '切换排序方向，当前降序' : '切换排序方向，当前升序'">
              {{ sortDesc ? '降序 ↓' : '升序 ↑' }}
            </button>
            <button
              v-for="v in ['grid', 'list'] as const"
              :key="v"
              :aria-label="v === 'grid' ? '图标视图' : '列表视图'"
              :aria-pressed="layout === v"
              @click="view(v)"
            >
              <AppIcon :name="v" />
            </button>
            <button aria-label="详情" :aria-pressed="details" @click="details = !details">
              <AppIcon name="info" />
            </button>
          </div>
        </div>
        <div v-if="progress" class="transfer-progress" role="status">
          <strong>{{ progress.percent == null ? '排队中' : progress.percent + '%' }}</strong>
          <span :title="progress.label">{{ progress.label }}</span>
          <button v-if="uploading" :disabled="stopping" @click="stopUpload">停止上传</button>
          <button v-if="readRequest" @click="stopRead">停止核对</button>
        </div>
        <div v-if="downloadProgress" class="transfer-progress download-progress" role="status">
          <strong>{{ downloadProgress.percent }}%</strong>
          <span :title="downloadProgress.label">{{ downloadProgress.label }}</span>
          <button aria-label="查看下载清单" @click="showManifest"><AppIcon name="list" :size="15" />清单</button>
          <button v-if="!atSource" class="source-link" :title="sourceLabel" :disabled="busy" @click="locateDownload">返回来源</button>
          <button @click="downloads.pause">暂停下载</button>
          <button @click="stopDownload">停止下载</button>
        </div>
        <div v-if="download?.state === 'paused' || (!busy && pausedUpload)" class="transfer-queues">
          <section v-if="download?.state === 'paused'" class="transfer-queue download-queue" :class="{ paused: !download.reason }" aria-label="下载任务">
            <div role="status">
              <div class="download-heading">
                <strong>{{ download.reason ? '下载中断' : '下载已暂停' }} · {{ downloadPosition }}{{ download.percent }}%</strong>
                <span v-if="!atSource" class="source-path" :title="sourceLabel">来源 · {{ sourceLabel }}</span>
              </div>
              <p class="download-file">
                <span :title="download.name">{{ download.name }}</span>
                <span>{{ downloadAmount }}</span>
              </p>
              <p v-if="download.reason">{{ download.reason }}</p>
            </div>
            <div class="queue-actions">
              <button class="primary" @click="downloads.resume()">继续下载</button>
              <button aria-label="查看下载清单" @click="showManifest"><AppIcon name="list" :size="15" />清单</button>
              <button v-if="!atSource" :disabled="busy" @click="locateDownload">返回来源</button>
              <button v-if="download.reason && (!atSource || !error)" @click="diagnoseDownload">{{ atSource ? '诊断此目录' : '诊断来源目录' }}</button>
              <button v-if="download.received || download.ordinal > 1" @click="downloads.resume(true)">从头下载</button>
              <button @click="downloads.cancel">取消下载</button>
            </div>
          </section>
          <section v-if="!busy && pausedUpload" class="transfer-queue" :class="{ verified: comparison === 'same' }" aria-label="上传队列">
            <div role="status">
              <template v-if="comparison === 'same'">
                <strong>核对完成 · 内容一致</strong>
                <p>主机上的「{{ pausedUpload.remaining[0]!.name }}」无需重复上传。</p>
                <p v-if="pausedUpload.remaining.length > 1">跳过后将继续上传剩余 {{ pausedUpload.remaining.length - 1 }} 个文件。</p>
              </template>
              <template v-else>
                <strong>{{ pausedUpload.reason ? '上传中断' : '上传已停止' }} · {{ uploadSummary(pausedUpload.total, pausedUpload.remaining.length, pausedUpload.skipped) }}</strong>
                <p>待上传「{{ pausedUpload.remaining[0]!.name }}」</p>
                <p v-if="uploadConflict">当前目录已有同名项目。{{ conflictDescription }}</p>
                <p v-else-if="pausedUpload.reason && pausedUpload.reason !== error">{{ pausedUpload.reason }}</p>
              </template>
            </div>
            <div class="queue-actions">
              <button v-if="!uploadConflict" class="primary" @click="continueUpload('retry')">{{ pausedUpload.reason ? '重试上传' : '继续上传' }}</button>
              <button v-if="uploadConflict && canCompare" :class="{ primary: !comparison }" @click="read(uploadConflict, 'compare')">{{ comparison ? '重新核对' : '核对内容' }}</button>
              <button v-if="uploadConflict || pausedUpload.reason" :class="{ primary: uploadConflict && (!canCompare || comparison === 'different') }" @click="ask('uploadAs')">换名上传</button>
              <button v-if="uploadConflict?.kind === 'file'" @click="continueUpload('overwrite')">覆盖并保留旧版本</button>
              <button v-if="pausedUpload.remaining.length > 1" :class="{ primary: comparison === 'same' }" @click="continueUpload('skip')">跳过并继续</button>
              <button v-else-if="comparison === 'same'" class="primary" @click="pausedUpload = undefined">保留主机文件</button>
              <button v-if="comparison !== 'same' || pausedUpload.remaining.length > 1" @click="pausedUpload = undefined">清空队列</button>
            </div>
          </section>
        </div>
        <div class="body">
          <div
            ref="pane"
            class="pane"
            :class="{ dropping }"
            tabindex="0"
            @dragover.prevent="dropping = !dragging"
            @dragleave="dropping = false"
            @drop.prevent="dragging ? endDrag() : dropFiles($event.dataTransfer?.files)"
            @click="onPaneClick"
            @contextmenu="showMenu($event)"
            @keydown="onPaneKey"
          >
            <h2>{{ title }}</h2>
            <div v-if="listingWindow && !searching()" class="directory-window" role="group" aria-label="大目录分批浏览" @click.stop>
              <b>目录共 {{ listingWindow.count }}{{ listingWindow.partial ? '+' : '' }} 项</b>
              <button :disabled="busy || !!pausedUpload || listingWindow.batch === 1" @click="changeBatch(listingWindow.batch - 1)">上一批</button>
              <select aria-label="目录批次" :value="listingWindow.batch" :disabled="busy || !!pausedUpload"
                @change="changeBatch(Number(($event.target as HTMLSelectElement).value))">
                <option v-for="batch in listingWindow.batches" :key="batch" :value="batch">第 {{ batch }} / {{ listingWindow.batches }} 批</option>
              </select>
              <button :disabled="busy || !!pausedUpload || listingWindow.batch === listingWindow.batches" @click="changeBatch(listingWindow.batch + 1)">下一批</button>
              <small>按名称分批，排序和筛选仅作用于本批。可用「分析此目录」跨批查找大文件。<template v-if="listingWindow.skipped">跳过 {{ listingWindow.skipped }} 项。</template><template v-if="listingWindow.partial">已达到 10 万项读取上限，仅显示部分目录。</template></small>
            </div>
            <p v-if="shortcutError" role="alert">{{ shortcutError }}</p>
            <p v-if="error || (!place.node && inventoryError)" role="alert">
              {{ error || inventoryError }}
              <button :disabled="busy" @click="refresh()">重新读取</button>
              <button v-if="place.node" @click="desktop?.diagnoseLocation(place.node, place.path)">诊断此目录</button>
            </p>
            <p v-if="download?.state === 'failed'" role="alert">
              <template v-if="!atSource">{{ sourceLabel }} · </template>「{{ download.name }}」{{ download.reason }}
              <button @click="downloads.resume(true)">重新下载</button>
              <button v-if="!atSource" :disabled="busy" @click="locateDownload">返回来源</button>
              <button v-else-if="!error" :disabled="busy" @click="downloads.cancel(); refresh()">重新读取</button>
              <button v-if="!atSource || !error" @click="diagnoseDownload">{{ atSource ? '诊断此目录' : '诊断来源目录' }}</button>
              <button @click="downloads.cancel">关闭提示</button>
            </p>
            <p v-if="busy && !progress" role="status">正在处理…</p>
            <div v-if="place.node && layout === 'list'" class="cols" role="row">
              <span />
              <button v-for="column in sortColumns" :key="column.key" type="button"
                :aria-pressed="sort === column.key" @click="order(column.key)">
                {{ column.label }}<span v-if="sort === column.key" :aria-label="sortDesc ? '降序' : '升序'">{{ sortDesc ? ' ↓' : ' ↑' }}</span>
              </button>
            </div>
            <div :class="['items', layout, icons, { sheet: place.node && layout === 'list', machines: !place.node }]">
              <button
                v-for="n in !place.node ? hosts : []"
                :key="n.id"
                class="item host"
                :disabled="n.status === 'offline'"
                @click="go(n)"
              >
                <span class="machine"><AppIcon name="computer" :size="31" /></span>
                <span class="machine-name"><b>{{ n.hostname }}</b>
                  <small><i :class="n.status" />{{ status(n) }} · {{ [n.os, n.arch].filter(Boolean).join(' / ') }}</small>
                </span>
                <span v-if="n.hardware" class="machine-spec">
                  <span v-if="n.hardware.cpu_model"><AppIcon name="cpu" :size="14" />{{ n.hardware.cpu_model }}</span>
                  <span v-if="n.hardware.memory_bytes"><AppIcon name="memory" :size="14" />{{ [memorySize(n.hardware.memory_bytes), memoryDetails(n.hardware)].filter(Boolean).join(' · ') }}</span>
                  <small v-if="n.hardware.machine || topology(n.hardware)">{{ [n.hardware.machine, topology(n.hardware)].filter(Boolean).join(' · ') }}</small>
                </span>
              </button>
              <button
                v-for="f in pageItems"
                :key="entryKey(f)"
                class="item"
                :class="{ chosen: picked.has(entryKey(f)), row: layout === 'list' }"
                :aria-pressed="picked.has(entryKey(f))"
                :draggable="finePointer && otherHosts && !place.trash && !busy && !place.node?.replica && f.kind !== 'other'"
                @dragstart="startDrag($event, f)" @dragend="endDrag"
                @click.stop="choose(f, $event)"
                @dblclick.stop="open(f)"
                @contextmenu.stop="showMenu($event, f)"
                @keydown.enter.prevent="open(f)"
                @keydown.space.prevent="toggle(f)"
              >
                <span
                  class="tick"
                  :class="{ on: picked.has(entryKey(f)) }"
                  role="checkbox"
                  :aria-checked="picked.has(entryKey(f))"
                  :aria-label="'选择 ' + entryLabel(f)"
                  @click.stop="toggle(f)"
                  @dblclick.stop
                ><AppIcon v-if="picked.has(entryKey(f))" name="check" :size="13" /></span>
                <span class="namecell">
                  <span v-if="f.kind === 'folder'" class="folder" /><span
                    v-else
                    class="paper"
                    :data-ext="f.name.split('.').pop()?.toLowerCase()"
                    >{{
                      f.name.includes('.') ? f.name.split('.').pop()?.slice(0, 5).toUpperCase() : 'FILE'
                    }}</span
                  ><span>{{ entryLabel(f) }}</span>
                </span>
                <template v-if="layout === 'list'">
                  <small>{{ f.kind === 'folder' ? '—' : bytes(f.size) }}</small>
                  <small>{{ kindLabel(f) }}</small>
                  <small>{{ when(f) }}</small>
                </template>
              </button>
            </div>
            <div v-if="menu" ref="menuPanel" class="menu" :style="{ left: menu.x + 'px', top: menu.y + 'px' }"
              @click.stop @contextmenu.stop.prevent @keydown.stop @keydown.esc.prevent="backFromMenu" @keydown.left.prevent="backFromMenu">
              <button v-if="menu.submenu && menu.submenu !== 'apps'" class="back" @click="backFromMenu"><AppIcon name="arrow-left" :size="15" />返回上一级</button>
              <template v-if="menu.submenu === 'apps'">
                <button :disabled="busy" @click="folderApp('backups', filePath())">
                  <AppIcon name="backups" :size="16" />{{ place.path.length ? '备份此目录' : '主机备份' }}
                </button>
                <button :disabled="busy" @click="folderApp('downloads', filePath())"><AppIcon name="downloads" :size="16" />下载到此处</button>
                <button v-for="app in fileApps" :key="app.id" @click="openFolderTool(app.id)">
                  <AppIcon :name="app.id" :size="16" />{{ app.label }}
                </button>
              </template>
              <template v-else-if="menu.submenu === 'create'">
                <button :disabled="busy || !place.node" @click="menu = null; ask('mkdir')">新建文件夹</button>
                <button :disabled="busy || !place.node" @click="menu = null; ask('mkfile')">新建文件</button>
                <button :disabled="busy || !place.node" @click="menu = null; uploader?.click()">上传</button>
                <button v-if="place.node?.local" :disabled="busy" @click="folderApp('downloads', filePath())">从网址下载到此处</button>
              </template>
              <template v-else-if="menu.submenu === 'more'">
                <button v-if="otherHosts && selection.length" :disabled="busy" @click="chooseDestination(selection.map(entryPath))">复制到其他主机</button>
                <button v-if="selection.length" :disabled="busy" @click="menu = null; pack()">压缩</button>
                <button v-if="menuEntry?.kind === 'folder'" :disabled="busy" @click="folderApp('backups', entryPath(menuEntry))">备份此文件夹</button>
                <button @click="copyPath(menuEntry)">复制路径</button>
                <button @click="share">分享</button>
                <button v-if="menuEntry" @click="details = true; menu = null">属性</button>
              </template>
              <template v-else>
                <button v-if="menuEntry" @click="open(menuEntry)">打开</button>
                <button data-submenu="create" :disabled="busy" @click="positionMenu('create')" @keydown.right.prevent="positionMenu('create')">
                  新建与上传<AppIcon name="arrow-right" :size="15" />
                </button>
                <button v-if="selection.length" :disabled="busy" @click="remember('copy')">复制</button>
                <button v-if="selection.length" :disabled="busy" @click="remember('cut')">剪切</button>
                <button v-if="clip && canPaste" :disabled="busy || clip.pasting" @click="menu = null; paste()">{{ sameHost ? '粘贴' : '跨主机粘贴' }}</button>
                <button v-if="menuEntry" :disabled="busy" @click="runMenuAction('rename')">重命名</button>
                <button v-if="menuEntry && selection.length" :disabled="busy || downloading" @click="runMenuAction('download')">{{ selection.length > 1 || menuEntry.kind !== 'file' ? '打包下载' : '下载' }}</button>
                <button v-if="isZip(menuEntry)" :disabled="busy" @click="runMenuAction('unzip')">解压</button>
                <button data-submenu="more" @click="positionMenu('more')" @keydown.right.prevent="positionMenu('more')">
                  更多操作<AppIcon name="arrow-right" :size="15" />
                </button>
                <button v-if="selection.length" :disabled="busy" @click="menu = null; ask('delete')">删除</button>
              </template>
            </div>
            <p v-if="!busy && !error && !(place.node ? entries : hosts).length" class="empty">
              {{ place.filter || place.typeFilter !== 'all' || place.hostStatus !== 'all' ? '没有匹配项' : place.node ? '此文件夹为空，可把文件拖到这里上传' : '暂无已注册主机' }}
              <button v-if="!place.node && (place.filter || place.hostStatus !== 'all')" type="button" @click="clearHostFilter">清除主机筛选</button>
            </p>
          </div>
          <aside v-if="details" class="detail">
            <h3>详细信息</h3>
            <AppIcon :name="selected ? 'files' : 'computer'" :size="38" />
            <h3>{{ selected?.name || title }}</h3>
            <p>
              {{
                selected
                  ? selected.kind === 'folder'
                    ? '文件夹'
                    : bytes(selected.size)
                  : place.node?.os || '主机位置'
              }}
            </p>
            <p v-if="selected">修改时间<br />{{ when(selected) }}</p>
            <p v-if="selected?.mode">权限<br />{{ selected.mode }}</p>
            <form v-if="selected && !place.trash" class="mode-form" @submit.prevent="saveMode">
              <label>修改权限<input v-model="modeDraft" maxlength="4" aria-label="八进制权限" /></label>
              <button :disabled="busy">保存权限</button>
            </form>
            <div v-if="selected?.kind === 'file' && versions.length" class="versions">
              <p>历史版本</p>
              <button v-for="item in versions" :key="item.id" :disabled="busy" @click="restoreVersion(item.id)">
                {{ new Date(item.created * 1000).toLocaleString() }} · {{ bytes(item.size) }}
              </button>
            </div>
            <button v-if="favoriteTarget" :disabled="busy" @click="saveFavorite(favoriteTarget, !favorite)">{{ favorite ? '取消收藏' : '收藏' }}</button>
            <p v-if="inspected && selected?.kind === 'folder'">大小<br />{{ bytes(inspected.size) }} · {{ inspected.files }} 项</p>
            <p v-if="place.trash && selected">原位置<br />/{{ (selected as TrashItem).original }}</p>
            <p v-if="selection.length > 1">已选 {{ selection.length }} 项<br />{{ bytes(selectedBytes) }}</p>
            <p v-if="place.node">所在路径<br />/{{ place.path.join('/') }}</p>
            <button v-if="place.node" @click="copyPath(selected)">复制路径</button>
          </aside>
        </div>
        <footer>
          <span
            ><template v-if="listingWindow && !searching()">本批 </template>{{ place.node ? entries.length : hosts.length }} {{ place.node ? '个项目' : '台主机'
            }}<template v-if="selection.length"> · 已选 {{ selection.length }} 项<template v-if="selectedBytes">，{{ bytes(selectedBytes) }}</template></template>
            <template v-if="usage"> · 可用 {{ storageBytes(usage.free) }} / {{ storageBytes(usage.total) }}</template></span
          >
          <div v-if="place.node && entries.length > 100">
            <button :disabled="place.page === 1" @click="place.page--">上一页</button> {{ place.page }} /
            {{ Math.ceil(entries.length / 100) }}
            <button :disabled="place.page * 100 >= entries.length" @click="place.page++">下一页</button>
          </div>
          <span v-if="meter" class="meter" role="progressbar" :aria-label="meter.label" :aria-valuenow="meter.percent ?? undefined" aria-valuemin="0" aria-valuemax="100"
            ><i v-if="meter.percent != null" :style="{ width: meter.percent + '%' }"
          /></span>
          <span v-else-if="dragging">将 {{ dragging.paths.length }} 项拖到左侧其他主机，松开后选择目标目录</span>
          <button v-else-if="folderChanged" :disabled="busy || !!pausedUpload || !!readRequest" @click="refresh()">已复制到此处，刷新目录</button>
          <span v-else-if="notice || clipboardHint" class="clipboard-hint">
            {{ notice || clipboardHint }}
            <button v-if="otherHosts && sameHost && !place.trash && clip?.op === 'copy'" :disabled="busy || clip.pasting"
              @click="chooseDestination(clip.paths)">选择目标主机</button>
          </span>
          <button v-if="selected && selected.kind !== 'other'" class="open-entry" :disabled="busy" @click="open(selected)">
            <span :title="selected.name">打开 {{ selected.name }}</span>
          </button>
        </footer>
      </div>
      </FileDesktop>
      <DownloadManifest v-if="download && download.state !== 'failed'" ref="manifest"
        :task="download" :location="sourceLabel" :amount="downloadAmount" :away="!atSource" :busy="busy"
        @toggle="downloading ? downloads.pause() : downloads.resume()" @locate="locateDownload" />
      <dialog ref="dialog" class="prompt" @cancel.stop @close="clearPreview(); replacement = undefined">
        <form @submit.prevent="submit">
          <h3>{{ mode === 'preview' ? selected?.name : dialogTitles[mode] }}</h3>
          <template v-if="mode === 'preview'"
            ><img v-if="imageURL" :src="imageURL" :alt="selected?.name" />
            <iframe v-else-if="pdfURL" :src="pdfURL" title="PDF 预览" class="pdf-preview" />
            <pre v-else>{{ preview }}</pre>
          </template>
          <template v-else-if="copyDialog">
            <p v-if="mode === 'share'">链接只在已登录的个人管理员之间打开，不会对外公开下载。</p>
            <p v-if="manualCopy">浏览器无法自动复制，请选中下方文字手动复制。</p>
            <input ref="copyInput" :value="copyValue" readonly :aria-label="mode === 'share' ? '分享链接' : '文件路径'" @click="copyInput?.select()" />
          </template>
          <template v-else-if="mode === 'replaceDownload' && download && replacement">
            <p>将清除「{{ sourceLabel }} / {{ download.name }}」已接收的 {{ bytes(download.received) }}，开始下载新选择的 {{ replacement.files.length }} 个文件。</p>
          </template>
          <template v-else-if="mode === 'purge' || mode === 'emptyTrash'">
            <p>{{ mode === 'emptyTrash' ? '清空回收站？其中的项目将永久删除。' : '永久删除选中的回收站项目？此操作不能还原。' }}</p>
          </template>
          <template v-else-if="mode === 'delete'">
            <p>{{ deleteTargets.length > 1 ? '将选中的 ' + deleteTargets.length + ' 项移到回收站？' : '将「' + baseName(deleteTargets[0] || '') + '」移到回收站？' }}文件夹会连同其中的内容一起移入，之后可以还原。</p>
            <ul v-if="deleteTargets.length > 1" class="delete-targets" aria-label="待删除项目">
              <li v-for="target in deleteTargets" :key="target">{{ baseName(target) }}</li>
            </ul>
          </template>
          <template v-else>
            <input ref="nameInput" v-model="name" required autofocus aria-label="名称" maxlength="255"
              :readonly="busy" :aria-invalid="!!nameError" :aria-describedby="nameError ? 'file-name-error' : undefined"
              @input="nameError = ''" />
            <p v-if="nameError" id="file-name-error" role="alert">{{ nameError }}</p>
          </template>
          <div>
            <button type="button" @click="dialog?.close()">{{ mode === 'preview' || copyDialog || busy ? '关闭' : '取消' }}</button
            ><button v-if="mode !== 'preview' && !copyDialog" class="primary" :disabled="busy">
              {{ mode === 'delete' || mode === 'purge' || mode === 'emptyTrash' ? '确认删除' : mode === 'replaceDownload' ? '替换并下载' : busy ? '保存中…' : '确定' }}
            </button>
          </div>
        </form>
      </dialog>
    </dialog></Teleport
  >
</template>
<style scoped src="./explorer.css"></style>
