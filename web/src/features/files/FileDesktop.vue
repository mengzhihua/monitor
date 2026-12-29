<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, ref, watch } from 'vue'
import HardwarePanel from '../../components/HardwarePanel.vue'
import { useHardwareClock } from '../../useHardwareClock'
import AppIcon from '../../components/AppIcon.vue'
import type { NodeInfo } from '../../api/hub/types'
import { shortcutKey, type DesktopShortcut } from './desktopShortcuts'
import FileDiagnostics from './FileDiagnostics.vue'
import DesktopClock from './DesktopClock.vue'
import DesktopAppIcon from './DesktopAppIcon.vue'
import DesktopLauncher from './DesktopLauncher.vue'
import DesktopWindow from './DesktopWindow.vue'
import { appIcon, appKey, useDesktopApps } from './desktopApps'
import type { DesktopCatalog, DesktopEntry, DesktopFolder, DesktopFiles, WorkspaceModuleHandle } from '../workspace/contracts'
import type { Sample } from './analysis'
import { activeTransfer, useHostTransfers, type HostTransfer, type CopySelection } from './transfers'

const TransferCenter = defineAsyncComponent(() => import('./TransferCenter.vue'))
const TransferDialog = defineAsyncComponent(() => import('./TransferDialog.vue'))

const SpaceAnalyzer = defineAsyncComponent(() => import('./SpaceAnalyzer.vue'))
type NasKey = ReturnType<typeof appKey>
type App = keyof typeof apps | 'launcher' | NasKey
type Window = App | 'desktop'
const props = defineProps<{
  catalog: DesktopCatalog
  account: string
  shortcuts: DesktopShortcut[]
  shortcutError: string
  nodes: NodeInfo[]
  recent: { node: NodeInfo; path: string[] }[]
  inventoryError: string
  loading: boolean
  busy: boolean
  locateBlocked: boolean
  transferStatus: string
  accountCheck?: string
  httpMode: boolean
}>()
const emit = defineEmits<{
  navigate: [node: NodeInfo | null, path: string[], trash?: boolean]
  locate: [node: NodeInfo, path: string[], file?: Sample | string]
  closeFiles: []
  copied: [destination: string, directory: string]
  unpin: [item: DesktopShortcut]
  refresh: []
  exit: []
}>()
const desktopTools = {
  files: { title: '文件管理', shortcut: '我的电脑', icon: 'computer', description: '在我的电脑中浏览和管理主机文件' },
  hosts: { title: '主机信息', shortcut: '主机信息', icon: 'server', description: '注册主机、连接状态与硬件配置' },
  recent: { title: '最近位置', shortcut: '最近位置', icon: 'history', description: '再次打开最近访问的主机目录' },
  analysis: { title: '空间分析', shortcut: '空间分析', icon: 'analysis', description: '查找大文件、重复文件和空间变化' },
  diagnostics: { title: '文件诊断', shortcut: '文件诊断', icon: 'charts', description: '检查主机连接、目录和传输' },
  help: { title: '使用帮助', shortcut: '使用帮助', icon: 'info', description: '查看云桌面操作说明与快捷键' },
} as const
const apps = {
  ...desktopTools,
  transfers: { title: '传输任务', icon: 'rsync', description: '查看、取消和继续跨主机复制任务' },
} as const
const builtins: DesktopEntry[] = (Object.keys(apps) as (keyof typeof apps)[]).map(id => ({
  id, label: apps[id].title, description: apps[id].description, icon: apps[id].icon,
  group: '桌面工具', shortcut: 'builtin', open: () => activate(id),
}))
const { byKey, pins, pinned, toggle, error: pinError } = useDesktopApps(() => props.account, () => props.catalog.apps)
const active = ref<Window>('desktop')
const draft = ref<CopySelection>()
const { jobs, pending, error: transferError, badge, reset: resetTransfers, update, submitted } = useHostTransfers(
  () => !props.accountCheck && !!props.account, () => active.value === 'transfers',
)
function requestCopy(input: CopySelection) { draft.value = input }
function showJob(job: HostTransfer) {
  draft.value = undefined
  submitted(job)
  activate('transfers')
}
watch(jobs, (current, previous) => {
  const runningIDs = new Set(previous.filter(activeTransfer).map(job => job.id))
  for (const job of current) {
    if (runningIDs.has(job.id) && !activeTransfer(job) && job.completed) emit('copied', job.to, job.directory)
  }
})
const showingFiles = computed(() => active.value === 'files')
const showingHosts = computed(() => active.value === 'hosts')
const now = useHardwareClock()
const running = ref<App[]>([])
const local = computed(() => props.nodes.find(node => node.local))
const tasks = ref<HTMLElement>()
const folders = ref<Record<string, DesktopFolder>>({})
const windows = new Map<string, WorkspaceModuleHandle>()
const runningApps = computed(() => running.value.flatMap(id => isNAS(id) ? byKey.value.get(id) ?? [] : []))
function isNAS(id: Window): id is NasKey { return id.startsWith('nas:') }
function title(id: Window) {
  if (id === 'desktop') return '桌面'
  if (id === 'launcher') return '应用中心'
  return isNAS(id) ? byKey.value.get(id)?.label : apps[id].title
}
function icon(id: Window) {
  if (id === 'desktop') return 'computer'
  if (id === 'launcher') return 'grid'
  return isNAS(id) ? appIcon(id.slice(4)) : apps[id].icon
}
function register(id: string, view: unknown) {
  if (view) windows.set(id, view as WorkspaceModuleHandle)
  else windows.delete(id)
}
function openApp(id: string, folder?: DesktopFolder) {
  const key = appKey(id)
  if (!byKey.value.has(key)) return
  if (folder) {
    if (folder.remote && (id !== 'backups' || !folder.remote.id)) return
    if (windows.get(id)?.canLeave?.() === false) {
      activate(key)
      return
    }
    folders.value[id] = folder
  }
  activate(key)
}
function fileLinks(id: string): DesktopFiles {
  const folder = folders.value[id]
  const remote = folder?.remote
  const node = remote ? props.nodes.find(n => !n.local && n.id === remote.id) : local.value
  const available = !!node && node.status !== 'offline' && !props.locateBlocked
  return {
    available, folder,
    open(path, file) {
      if (!node || !available || props.locateBlocked) return
      const parts = path === '.' ? [] : path.split('/')
      if (parts.some(part => !part || part === '.' || part === '..' || part.includes('\\'))) return
      const name = file ? parts.pop() : undefined
      activate('files')
      emit('locate', node, parts, name)
    },
  }
}
function canLeave() {
  for (const [id, view] of windows) {
    if (view.canLeave?.() === false) {
      activate(appKey(id))
      return false
    }
  }
  return true
}
function exit() { if (canLeave()) emit('exit') }
function resetApplications() {
  draft.value = undefined
  resetTransfers()
  // Files and diagnostics have their own session reset handlers. Keep an
  // active one visible so the new account can resume from a clean view.
  const keep = active.value === 'files' || active.value === 'diagnostics' ? active.value : undefined
  running.value = keep ? [keep] : []
  active.value = keep ?? 'desktop'
  folders.value = {}
  diagnosticLocation.value = undefined
  analysisLocation.value = undefined
}
watch(() => props.account, () => {
  resetApplications()
  void update()
})
watch(() => props.accountCheck, check => { if (check) draft.value = undefined })
watch(byKey, available => {
  // Revocation and plugin removal must unmount even minimized windows.
  for (const key of running.value) {
    if (!isNAS(key) || available.has(key)) continue
    running.value = running.value.filter(other => other !== key)
    delete folders.value[key.slice(4)]
    if (active.value === key) activate('desktop')
  }
})
const maximized = ref(true)
const titlebar = ref<HTMLHeadingElement>()
const frame = ref<HTMLElement>()
const position = ref<{ left: number; top: number } | null>(null)
let drag: { pointer: number; left: number; top: number; x: number; y: number } | null = null

function beginDrag(event: PointerEvent) {
  if (maximized.value || event.button !== 0 || !frame.value || matchMedia('(max-width:720px)').matches) return
  const handle = event.currentTarget as HTMLElement
  handle.setPointerCapture(event.pointerId)
  drag = {
    pointer: event.pointerId,
    left: frame.value.offsetLeft,
    top: frame.value.offsetTop,
    x: event.clientX,
    y: event.clientY,
  }
}
function moveDrag(event: PointerEvent) {
  if (drag?.pointer !== event.pointerId || !frame.value) return
  position.value = { left: drag.left + event.clientX - drag.x, top: drag.top + event.clientY - drag.y }
}
function toggleSize() {
  if (!matchMedia('(max-width:720px)').matches) maximized.value = !maximized.value
}
const desktopButton = ref<HTMLButtonElement>()
const launcher = ref<InstanceType<typeof DesktopLauncher>>()
const online = computed(() => props.nodes.filter((n) => n.status === 'live').length)
const desktopLinks = computed(() => props.shortcuts.map(item => {
  const node = props.nodes.find(n => n.id === item.nodeID)
  const host = node?.hostname ?? item.hostname
  return { item, node, label: [host, ...item.path].join(' / '), title: item.path.at(-1) || host }
}))
function activate(app: Window) {
  if (isNAS(app) && !byKey.value.has(app)) return
  if (app !== 'desktop' && !running.value.includes(app)) running.value.push(app)
  if (app === 'hosts' && !showingHosts.value && !props.loading) emit('refresh')
  active.value = app
  void nextTick(() => {
    if (app !== active.value) return
    const focus = app === 'desktop' ? desktopButton.value : titlebar.value
    if (app === 'launcher' && matchMedia('(pointer:fine)').matches) launcher.value?.focus()
    else focus?.focus({ preventScroll: true })
    tasks.value?.querySelector('[aria-pressed=true]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  })
}
function openLocation(node: NodeInfo | null, path: string[] = []) {
  emit('navigate', node, path)
  activate('files')
}
function closeWindow(id: Window) {
  if (isNAS(id)) {
    const name = id.slice(4)
    if (windows.get(name)?.canLeave?.() === false) return
    delete folders.value[name]
  }
  if (id === 'files') emit('closeFiles')
  if (id === 'diagnostics') diagnosticLocation.value = undefined
  if (id === 'analysis') analysisLocation.value = undefined
  running.value = running.value.filter(other => other !== id)
  if (active.value === id) activate('desktop')
}
function status(node: NodeInfo) {
  return node.status === 'live' ? '在线' : node.status === 'stale' ? '数据过期' : '离线'
}
const diagnosticLocation = ref<{ nodeID: string; path: string }>()
const diagnosticSession = ref(0)
function diagnoseLocation(node: NodeInfo, path: string[]) {
  diagnosticSession.value++
  diagnosticLocation.value = { nodeID: node.id, path: path.join('/') || '.' }
  activate('diagnostics')
}
const analysisLocation = ref<{ nodeID: string; path: string[] }>()
const analysisSession = ref(0)
function analyzeLocation(node?: NodeInfo, path: string[] = []) {
  analysisSession.value++
  analysisLocation.value = node ? { nodeID: node.id, path: [...path] } : undefined
  activate('analysis')
}
function locate(node: NodeInfo, path: string[], file?: Sample | string) {
  if (props.locateBlocked) return
  activate('files')
  emit('locate', node, path, file)
}
function openTrash(node: NodeInfo) {
  if (props.locateBlocked) return
  activate('files')
  emit('navigate', node, [], true)
}
defineExpose({ canLeave, requestCopy, showingFiles, exit, openApp, resetApplications, showingHosts, showFiles: () => activate('files'), diagnoseLocation, analyzeLocation })
</script>

<template>
  <div class="desktop-shell">
    <nav class="app-dock" aria-label="桌面应用栏">
      <button class="brand" :aria-current="active === 'launcher' ? 'page' : undefined" @click="activate('launcher')">
        <AppIcon name="grid" :size="23" />应用中心
      </button>
      <button
        ref="desktopButton"
        :aria-current="active === 'desktop' ? 'page' : undefined"
        @click="activate('desktop')"
      >
        <AppIcon name="computer" />
        桌面
      </button>
      <button
        v-for="(app, id) in desktopTools"
        :key="id"
        :aria-current="active === id ? 'page' : undefined"
        @click="activate(id)"
      >
        <AppIcon :name="id === 'files' ? 'files' : app.icon" />
        {{ app.title }}
      </button>
      <button class="leave" @click="exit">
        <AppIcon name="logout" />
        返回监控
      </button>
    </nav>
    <div class="surface">
      <section
        v-show="active === 'desktop' || !maximized"
        :inert="active !== 'desktop'"
        class="desktop-space"
        aria-label="桌面快捷方式"
      >
        <aside class="widgets">
          <DesktopClock class="clock-widget" />
          <button v-if="local" class="host-card" @click="activate('hosts')">
            <span><i :class="{ live: local.status === 'live' }"></i>{{ status(local) }} · 本机</span>
            <strong>{{ local.hostname }}</strong>
            <small>{{ local.os }} / {{ local.arch }}</small>
          </button>
        </aside>
        <div class="desk-content">
          <div class="shortcuts">
            <button class="launcher-link" @click="activate('launcher')">
              <span class="app-art launcher-art"><AppIcon name="grid" :size="30" /></span>应用中心
            </button>
            <button
              v-for="(app, id) in desktopTools"
              :key="id"
              @click="id === 'files' ? openLocation(null) : activate(id)"
            >
              <span :class="['app-art', id]"><AppIcon :name="app.icon" :size="34" /></span>
              {{ app.shortcut }}
            </button>
          </div>
          <div v-if="pinned.length" class="shortcuts pinned-apps" role="group" aria-label="桌面应用">
            <button v-for="app in pinned" :key="app.id" :title="app.description" @click="openApp(app.id)">
              <DesktopAppIcon :app="app" />
              <span>{{ app.label }}</span>
            </button>
          </div>
          <div v-if="desktopLinks.length" class="pinned-places" aria-label="固定位置" role="group">
            <div v-for="link in desktopLinks" :key="shortcutKey(link.item)" class="pinned-place">
              <button class="open-place" :aria-label="'打开 ' + link.label" :title="link.label"
                :disabled="!link.node || link.node.status === 'offline'" @click="link.node && openLocation(link.node, link.item.path)">
                <span class="app-art pinned-art"><AppIcon :name="link.item.path.length ? 'files' : 'server'" :size="28" /></span>
                <strong>{{ link.title }}</strong>
                <small>{{ !link.node ? (loading ? '读取中' : '不可用') : link.node.status === 'offline' ? '离线' : link.item.path.length ? link.node.hostname : '主机根目录' }}</small>
              </button>
              <button class="remove-place" :aria-label="'移除快捷方式 ' + link.label" title="移除快捷方式" @click="emit('unpin', link.item)">×</button>
            </div>
          </div>
          <p v-if="shortcutError || pinError" role="alert">{{ shortcutError || pinError }}</p>
        </div>
      </section>
      <section
        ref="frame"
        v-show="active !== 'desktop'"
        :style="position ? { '--left': position.left + 'px', '--top': position.top + 'px' } : undefined"
        class="app-window"
        :class="{ floating: !maximized }"
        aria-label="应用窗口"
      >
        <div class="titlebar">
          <h2
            ref="titlebar"
            tabindex="-1"
            @pointerdown="beginDrag"
            @pointermove="moveDrag"
            @lostpointercapture="drag = null"
            @dblclick="toggleSize"
          >
            <AppIcon :name="icon(active)" :size="16" />
            {{ title(active) }}
          </h2>
          <button aria-label="最小化窗口" title="最小化" @click="activate('desktop')">−</button>
          <button class="maximize" :aria-label="maximized ? '还原窗口' : '最大化窗口'" @click="toggleSize">
            <AppIcon name="expand" :size="15" />
          </button>
          <button :disabled="active === 'files' && busy" aria-label="关闭窗口" @click="closeWindow(active)">
            <AppIcon name="close" :size="15" />
          </button>
        </div>
        <div v-if="active === 'launcher'" class="scope">
          <AppIcon name="server" :size="14" />本机服务 · {{ catalog.hostname }}<span>可从远程主机目录发起文件备份</span>
        </div>
        <DesktopLauncher ref="launcher" v-if="running.includes('launcher')" :block-navigation="busy || locateBlocked" v-show="active === 'launcher'"
          :apps="catalog.apps" :builtins="builtins" :monitor="catalog.monitor" :pins="pins" :running="running" :error="pinError" @pin="toggle" @open="openApp" />
        <DesktopWindow v-for="app in runningApps" v-show="active === appKey(app.id)" :key="app.id"
          :ref="el => register(app.id, el)" :catalog="catalog" :app="app" :visible="active === appKey(app.id)"
          :pinned="pins.includes(app.id)" :files="fileLinks(app.id)"
          @close="closeWindow(appKey(app.id))" @pin="toggle(app.id)" @launcher="activate('launcher')"
          @desktop="activate('desktop')" @analyze="analyzeLocation(local)" @local="openApp('backups', { path: '.' })" />
        <div v-show="active === 'files'" class="file-content"><slot /></div>
        <div v-if="active === 'hosts'" class="utility">
          <header>
            <div>
              <h3>注册主机</h3>
              <p>{{ nodes.length }} 台主机 · {{ online }} 台在线</p>
            </div>
            <button :disabled="loading" @click="emit('refresh')">
              <AppIcon name="refresh" :size="16" />
              刷新主机
            </button>
          </header>
          <p v-if="inventoryError" role="alert">{{ inventoryError }}</p>
          <p v-else-if="loading && !nodes.length" role="status">正在读取主机…</p>
          <p v-else-if="!nodes.length">暂无可见主机</p>
          <ul>
            <li v-for="node in nodes" :key="node.id" class="host-info">
              <span class="host-symbol"><AppIcon name="server" :size="26" /></span>
              <div>
                <strong>{{ node.hostname }}</strong>
                <span>{{ [node.os, node.arch, node.version].filter(Boolean).join(' · ') }}</span>
              </div>
              <small :class="node.status">{{ status(node) }}</small>
              <button :disabled="node.status === 'offline'" @click="openLocation(node)">浏览文件</button>
              <HardwarePanel v-if="node.hardware || node.readings" light :hardware="node.hardware" :readings="node.readings"
                :os="node.os" :arch="node.arch" :interval="node.update_every" :now="now" :status="node.status" />
            </li>
          </ul>
        </div>
        <div v-if="active === 'recent'" class="utility">
          <h3>最近访问的目录</h3>
          <p v-if="!recent.length">从「我的电脑」打开主机目录后，可以在这里再次访问。</p>
          <ul>
            <li v-for="entry in recent" :key="JSON.stringify([entry.node.id, entry.path])">
              <button
                class="recent-place"
                :disabled="entry.node.status === 'offline'"
                @click="openLocation(entry.node, entry.path)"
              >
                <AppIcon name="files" :size="26" />
                <span>
                  <strong>{{ entry.path.at(-1) || entry.node.hostname }}</strong>
                  <small>{{ entry.node.hostname }} / {{ entry.path.join(' / ') }}</small>
                </span>
              </button>
            </li>
          </ul>
        </div>
        <TransferCenter v-if="active === 'transfers'" :jobs="jobs" :pending="pending" :error="transferError"
          :nodes="nodes" :blocked="locateBlocked" @locate="locate" @files="activate('files')" @update="update" />
        <FileDiagnostics v-if="running.includes('diagnostics')" v-show="active === 'diagnostics'"
          :key="diagnosticSession" :nodes="nodes" :location="diagnosticLocation" />
        <SpaceAnalyzer v-if="running.includes('analysis')" v-show="active === 'analysis'" :key="'analysis-' + analysisSession"
          :nodes="nodes" :location="analysisLocation" :loading="loading" :inventory-error="inventoryError" :blocked="locateBlocked"
          @refresh="emit('refresh')" @locate="locate" @trash="openTrash" />
        <div v-if="active === 'help'" class="utility guide">
          <h3>桌面使用帮助</h3>
          <template v-if="httpMode">
            <h4>当前连接使用 HTTP 明文传输</h4>
            <p>登录凭据、文件内容和操作可能被截获或篡改。要关闭 HTTP，请返回监控，在「插件管理」的「个人插件」中取消勾选「允许 HTTP 文件管理」。</p>
          </template>
          <h4>应用中心与 Docker</h4>
          <p>在「应用中心」搜索应用，用图钉固定到桌面。容器、存储和下载等应用操作的是当前监控服务所在的本机，不会跟随文件浏览切换到远程主机。容器需要本机已有可访问的 Docker 或 Podman 运行时。在本机文件夹内打开「目录应用」，即可备份或下载到该目录。在远程主机目录中点「备份此目录」，备份和恢复都在该主机内完成。</p>
          <h4>打开主机文件</h4>
          <p>点击桌面的「我的电脑」，选择在线主机。可以双击文件夹进入，也可以选中项目后点「打开」。</p>
          <h4>跨主机复制</h4>
          <p>把文件拖到左侧另一台主机，或选中项目点「复制」，在底部点「选择目标主机」。也可以进入另一台主机的目标目录，点「跨主机粘贴」。也可用 Ctrl 或 ⌘ 配合 C、V。点桌面任务栏的双箭头查看「传输任务」。同名文件夹可整体保留两份或跳过。中断后点「继续复制」，已完成的项目会保留，未完成的文件从头复制。剪切仅限同一主机。</p>
          <h4>分析存储空间</h4>
          <p>在「空间分析」中选择主机，或在文件管理中点「分析此目录」。点击子目录可继续分析，点「定位」会打开文件所在目录并选中它。榜单按文件的逻辑大小和修改时间排列，报告不会自动删除文件。</p>
          <h4>在应用间切换</h4>
          <p>
            左侧应用栏可切换到桌面、文件管理或主机信息。最小化后，任务栏会显示传输进度或待处理提示。点「文件管理」可回到原来的目录。
          </p>
          <h4>批量下载</h4>
          <p>
            在图标或列表中勾选多个文件，点「打包下载」。只选普通文件时，浏览器会合成一个 ZIP，主机目录保持原样。每次最多下载 128 MiB。选择中有文件夹时，会先在主机上压缩，再下载生成的 ZIP。
          </p>
          <p>
            下载时可以继续浏览其他目录和主机。点「清单」查看来源和每个文件的进度。暂停或断线后，点「继续下载」保留已收完的分块和文件，点「返回来源」回到原目录。文件已变化时请重新下载。停止、取消、替换任务、关闭文件窗口或重载网页会清除进度。
          </p>
          <h4>上传和预览</h4>
          <p>
            进入目录后点「上传」，或把多个文件拖入文件区。上传中断时可从当前文件重试，遇到重名可换名上传，或跳过并继续。大小相同的文件可点击「核对内容」，逐块比对主机文件与本地文件。核对不会改动主机文件。切换目录或选择新文件会清空待上传队列。
          </p>
          <p>
            8 MiB 以内的文本和常用图片可直接预览。删除的项目进入回收站，可还原或永久删除。搜索框可切换为搜索子目录，回车开始搜索。
          </p>
        </div>
      </section>
      <div class="taskbar" aria-label="桌面任务栏">
        <button aria-label="显示桌面" title="显示桌面" @click="activate('desktop')">
          <AppIcon name="operations" :size="17" />
        </button>
        <div ref="tasks" class="tasks">
          <button
            v-for="id in running"
            :key="id"
            :aria-pressed="active === id"
            @click="activate(active === id ? 'desktop' : id)"
          >
            <AppIcon :name="icon(id)" :size="15" />
            {{ title(id) }}
            <span v-if="id === 'files' && active !== id && transferStatus" class="transfer-status">{{ transferStatus }}</span>
          </button>
        </div>
        <button class="host-transfers" aria-label="查看传输任务" title="传输任务 · 跨主机复制" @click="activate('transfers')">
          <AppIcon name="rsync" :size="19" /><span v-if="badge" :class="{ warning: badge === '!' }">{{ badge }}</span>
        </button>
        <button v-if="httpMode" class="http-mode" title="当前通过 HTTP 明文传输，点此查看风险与关闭方法" @click="activate('help')">HTTP 明文</button>
        <button class="connections" aria-label="查看主机连接状态" @click="activate('hosts')">
          <i :class="{ live: online }" />
          {{ inventoryError ? '读取失败' : loading ? '读取中' : online + ' / ' + nodes.length + ' 在线' }}
        </button>
      </div>
    </div>
    <TransferDialog v-if="draft" :draft="draft" :nodes="nodes" @close="draft = undefined" @submitted="showJob" />
  </div>
</template>
<style scoped src="./desktop.css"></style>
