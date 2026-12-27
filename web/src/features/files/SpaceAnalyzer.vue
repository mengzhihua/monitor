<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { auth } from '../../api/auth'
import { ApiError, send } from '../../api/transport'
import type { NodeInfo } from '../../api/hub/types'
import AppIcon from '../../components/AppIcon.vue'
import { bytes } from '../../size'
import { blankFilter, filterParams, filterSummary, groups, partialNote, reportCSV, type AnalysisReport, type Filter, type Sample } from './analysis'
import { disconnected, fileMessage } from './fileErrors'
import { saveFile } from './useFileDownload'
import DuplicateFiles from './DuplicateFiles.vue'
import SpaceChanges from './SpaceChanges.vue'
import type { Scope } from './spaceChanges'
import SpaceReport from './SpaceReport.vue'

const props = defineProps<{
  nodes: NodeInfo[]; location?: { nodeID: string; path: string[] }; loading: boolean; inventoryError: string; blocked: boolean
}>()
const emit = defineEmits<{ refresh: []; locate: [node: NodeInfo, path: string[], file?: Sample]; trash: [node: NodeInfo] }>()
const hostID = ref(props.location?.nodeID)
const host = computed(() => props.nodes.find(n => hostID.value == null ? n.local : n.id === hostID.value))
const duplicateHosts = computed(() => {
  const seen = new Set<string>()
  const duplicates = new Set<string>()
  for (const n of props.nodes) {
    if (seen.has(n.hostname)) duplicates.add(n.hostname)
    seen.add(n.hostname)
  }
  return duplicates
})
const connected = computed(() => !!host.value && host.value.status !== 'offline')
const path = ref(props.location?.path ?? [])
const directory = computed(() => path.value.join('/') || '.')
const pane = ref<HTMLElement>()
const advanced = ref(false)
const applied = ref(blankFilter())
const draft = ref(blankFilter())
const summary = computed(() => filterSummary(applied.value))
const request = shallowRef<AbortController>()
const checking = ref(false)
const report = shallowRef<AnalysisReport>()
const scope = shallowRef<Scope>()
const volume = computed(() => report.value?.root_volume)
const retained = computed(() => report.value?.retained)
const warning = computed(() => report.value && partialNote(report.value))
const error = ref('')
const validation = ref('')
let requested = !!props.location

function stop() {
  request.value?.abort()
  request.value = undefined
}
function clear() {
  stop()
  report.value = undefined
  scope.value = undefined
  error.value = ''
  validation.value = ''
}
function resetHost() {
  clear()
  requested = false
  path.value = []
  applied.value = blankFilter()
  draft.value = blankFilter()
  advanced.value = false
}
const unsubscribe = auth.onChange(() => { resetHost(); hostID.value = undefined })
onBeforeUnmount(() => { unsubscribe(); stop() })

async function analyze(nextPath = path.value, filter: Filter = applied.value, duplicates = false) {
  const node = host.value
  if (!node || !connected.value || request.value) return
  let params: Record<string, string>
  try { params = filterParams(filter) }
  catch (reason) { validation.value = fileMessage(reason); return }
  if (path.value.join('/') !== nextPath.join('/') || JSON.stringify(applied.value) !== JSON.stringify(filter)) report.value = undefined
  path.value = nextPath
  applied.value = { ...filter }
  advanced.value = false
  validation.value = ''
  error.value = ''
  pane.value?.scrollTo({ top: 0 })
  const token = auth.token
  const controller = new AbortController()
  const requestedScope = { origin: window.location.origin, local: node.local, id: node.id, hostname: node.hostname,
    path: directory.value, filters: { ...params } }
  checking.value = duplicates
  if (duplicates) params.duplicates = '1'
  request.value = controller
  if (!nextPath.length && !summary.value) params.retained = '1'
  try {
    const result = await send<AnalysisReport>('POST', '/api/v1/files/analyze?node=' + encodeURIComponent(node.local ? '' : node.id),
      { path: directory.value, ...params }, controller.signal, 20000)
    if (controller.signal.aborted || token !== auth.token) return
    if (!result?.total || !Array.isArray(result.files) || !Array.isArray(result.folders)) throw new Error('主机未返回有效报告，请检查版本')
    if (duplicates && !Array.isArray(result.duplicates?.groups)) throw new Error('该主机尚不支持查重，请升级对应的 Monitor 服务。')
    if (result.duplicates && (!Array.isArray(result.duplicates.groups) || result.duplicates.groups.some(group =>
      !Array.isArray(group?.files) || group.files.length < 2 || group.files.some(file => !file?.path || !Object.hasOwn(groups, file.kind))))) {
      throw new Error('主机返回的重复文件分组不完整，请重新查找。')
    }
    scope.value = requestedScope
    report.value = result
  } catch (e) {
    if (controller.signal.aborted || token !== auth.token) return
    if (e instanceof ApiError && [401, 403].includes(e.status)) report.value = undefined
    if (disconnected(e)) emit('refresh')
    error.value = e instanceof ApiError && (e.status === 404 || e.detail.includes('未知文件操作'))
      ? '当前主机尚不支持空间分析，请升级对应的 Monitor 服务。'
      : e instanceof ApiError && !e.status ? '未收到分析结果，请检查连接后重试。' : fileMessage(e)
  } finally {
    if (request.value === controller) request.value = undefined
  }
}
watch(() => host.value?.id, (id, old) => {
  if (old !== undefined && id !== old) clear()
  if (id !== undefined && requested) {
    requested = false
    void analyze()
  }
}, { immediate: true })

function editFilter() {
  draft.value = { ...applied.value }
  validation.value = ''
  advanced.value = !advanced.value
}
function exportReport() {
  if (!report.value || !host.value) return
  const r = report.value
  const csv = reportCSV(r, host.value.hostname, '/' + path.value.join('/'), summary.value)
  saveFile('空间分析-' + r.at + '.csv', new Blob([csv], { type: 'text/csv;charset=utf-8' }))
}
function openFolder(name: string) {
  const node = host.value
  if (node && connected.value && !props.blocked && !request.value && report.value?.folders.some(f => f.name === name)) {
    emit('locate', node, [...path.value, name])
  }
}
function locate(file?: Sample) {
  const node = host.value
  if (node && connected.value && !props.blocked) emit('locate', node, file ? file.path.split('/').slice(0, -1) : path.value, file)
}
</script>

<template>
  <section class="analyzer" ref="pane" aria-label="空间分析" :aria-busy="!!request">
    <div class="content">
      <div class="controls">
        <label class="host"><AppIcon name="server" :size="19" />
          <select aria-label="分析主机" :value="host?.id" @change="resetHost(); hostID = ($event.target as HTMLSelectElement).value">
            <option v-if="!host" disabled selected>选择主机</option>
            <option v-for="node in nodes" :key="node.id" :value="node.id">
              {{ node.hostname }} · {{ node.local ? '本机' : duplicateHosts.has(node.hostname) ? node.id : '远程' }}{{ node.status === 'offline' ? ' · 离线' : node.status === 'stale' ? ' · 数据过期' : '' }}
            </option>
          </select>
        </label>
        <button title="刷新主机列表" aria-label="刷新主机列表" :disabled="loading" @click="emit('refresh')"><AppIcon name="refresh" :size="16" /></button>
        <button :aria-expanded="advanced" :disabled="!!request" @click="editFilter"><AppIcon name="search" :size="16" />高级筛选</button>
        <button v-if="request" @click="stop">取消分析</button>
        <button v-else-if="!advanced" class="primary" :disabled="!connected" @click="analyze()">{{ report ? '重新分析' : '开始分析' }}</button>
        <button v-if="!request && !advanced" :disabled="!connected" aria-describedby="duplicate-help"
          @click="analyze(path, applied, true)">查找重复文件</button>
        <button v-if="report" :disabled="!!request" @click="exportReport"><AppIcon name="download" :size="16" />导出 CSV</button>
      </div>
      <div class="path">
        <button :disabled="!path.length || !connected || !!request" @click="analyze([])">管理根目录</button>
        <button v-if="path.length" :disabled="!connected || !!request" @click="analyze(path.slice(0, -1))">上一级</button>
        <b>/{{ path.join(' / ') }}</b>
        <button :disabled="!connected || blocked || !!request" @click="locate()"><AppIcon name="files" :size="16" />在文件管理中打开</button>
      </div>
      <p v-if="!advanced" id="duplicate-help" class="note">仅「查找重复文件」会在所选主机读取同大小的非空文件，按当前筛选核对内容。最多纳入 1 万个文件，累计最多读取 256 MiB，可能唤醒硬盘，不自动删除。</p>
      <form v-if="advanced" aria-label="分析筛选" @submit.prevent="analyze(path, draft)">
        <label>文件名包含<input v-model="draft.query" type="search" maxlength="255" placeholder="不限"></label>
        <label>文件类型<select v-model="draft.kind">
          <option value="">所有类型</option><option v-for="(g, key) in groups" :key="key" :value="key">{{ g.title }}</option>
        </select></label>
        <label>扩展名<input v-model="draft.extension" maxlength="64" placeholder="例如 tar.gz"></label>
        <label>最小值 (MiB)<input v-model="draft.min" type="number" min="0" step="any" placeholder="不限"></label>
        <label>最大值 (MiB)<input v-model="draft.max" type="number" min="0" step="any" placeholder="不限"></label>
        <label>修改日期从<input v-model="draft.from" type="date"></label>
        <label>修改日期至<input v-model="draft.to" type="date"></label>
        <div class="buttons">
          <button type="button" @click="draft = blankFilter(); validation = ''">重置</button>
          <button class="primary" :disabled="!connected">应用筛选</button>
        </div>
        <p v-if="validation" role="alert">{{ validation }}</p>
      </form>
      <p v-if="summary" class="filter-summary">当前筛选 · {{ summary }}
        <button :disabled="!connected || !!request" @click="analyze(path, blankFilter())">清除筛选</button>
      </p>
      <p v-if="inventoryError || (!host && !loading)" role="alert">{{ inventoryError || '主机不可见，请重新选择或刷新主机列表。' }}</p>
      <p v-else-if="host?.status === 'offline'" class="notice" role="status">主机离线，请在重新连接后分析。{{ report ? '下方为上次结果。' : '' }}</p>
      <p v-else-if="request" class="scanning" role="status">{{ checking ? '正在所选主机核对文件内容…' : '正在统计目录和文件大小…' }}</p>
      <p v-if="error" role="alert">{{ error }}{{ report ? ' 下方保留上次结果。' : '' }}</p>
      <p v-if="blocked" class="notice">请先完成或取消文件窗口中待处理的操作，再定位文件。</p>
      <template v-if="report">
        <div class="stamp">
          <span>检查 {{ report.visited.toLocaleString() }} 项 · {{ new Date(report.at * 1000).toLocaleString() }}</span>
          <span>榜单各显示前 {{ report.top }} 项</span>
        </div>
        <p v-if="warning" class="notice" role="status">部分结果 · {{ warning }}。可进入子目录单独分析。</p>
        <SpaceChanges v-if="scope" :key="JSON.stringify(scope)" :report="report" :scope="scope"
          :busy="!!request" :blocked="!connected || blocked" @folder="openFolder" />
        <DuplicateFiles v-if="report.duplicates" :key="report.at" :result="report.duplicates"
          :disabled="!connected || !!request || blocked" @locate="locate" />
        <div v-if="volume || retained" class="storage" role="group" aria-label="管理根目录空间">
          <div v-if="volume" class="volume">
            <span>管理根目录所在卷</span>
            <b>可用 {{ bytes(volume.free) }} / {{ bytes(volume.total) }}</b>
            <div class="bar"><i :style="{ width: (100 - volume.free / volume.total * 100) + '%' }" /></div>
          </div>
          <template v-if="retained">
            <div><span>回收站</span><b>{{ bytes(retained.trash) }}</b></div>
            <div><span>历史版本</span><b>{{ bytes(retained.versions) }}</b></div>
            <div><span>手动备份</span><b>{{ bytes(retained.backups) }}</b></div>
            <button :disabled="!connected || blocked || !!request" @click="host && emit('trash', host)">查看回收站</button>
          </template>
        </div>
        <SpaceReport :report="report" :disabled="!connected || !!request" :blocked="blocked"
          @folder="analyze([...path, $event])" @locate="locate" />
      </template>
      <section v-else-if="!request" class="empty">
        <div class="symbol"><AppIcon name="analysis" :size="48" /></div>
        <h3>查找占用空间的文件</h3>
        <p>选择主机后点「开始分析」，查看各类文件的大小、占用最多的目录和文件榜单。</p>
        <p>也可以在文件管理中打开目标文件夹，点「分析此目录」。</p>
      </section>
      <p class="note">榜单按普通文件的逻辑大小统计，硬链接按路径计数，跳过符号链接和上传临时文件。未筛选的根目录报告单列回收站、历史版本和手动备份的大小，含记录信息。单次最多检查 10 万项，扫描时间预算 8 秒。结果不代表可释放的磁盘空间。</p>
    </div>
  </section>
</template>

<style scoped>
.analyzer { flex:1; min-height:0; min-width:0; overflow:auto; overscroll-behavior:contain; background:#f2f6fb; color:#233b58; container-type:inline-size; }
.content { max-width:1240px; margin:0 auto; padding:clamp(10px,2.1cqw,26px); overflow-wrap:anywhere; }
.analyzer :deep(*) { box-sizing:border-box; }
.analyzer :deep(button), input, select { max-width:100%; min-width:0; min-height:34px; padding:6px 11px; background:white; color:#2d4762; font:inherit; border:1px solid #d3dfec; border-radius:7px; }
.analyzer :deep(button) { display:inline-flex; justify-content:center; align-items:center; gap:6px; cursor:pointer; }
.analyzer :deep(button:hover:not(:disabled)) { background:#e7f0fd; color:#175bb5; border-color:#a1bee5; }
.analyzer :deep(button:disabled) { opacity:.56; cursor:default; }
.analyzer :deep(:focus-visible) { outline:2px solid #2372db; outline-offset:1px; }
.analyzer button.primary { background:#2465ce; color:white; border-color:#2465ce; }
.analyzer button.primary:hover:not(:disabled) { background:#1d55b0; color:white; }
.controls, .path, .buttons, .stamp, .filter-summary { display:flex; flex-wrap:wrap; align-items:center; gap:8px; }
.host { display:flex; align-items:center; gap:7px; flex:1 1 180px; min-width:0; }
.host select { flex:1; max-width:380px; }
.path { margin:10px 0; font-size:13px; }
.path b { flex:1; min-width:36px; }
.path button { font-size:13px; background:transparent; border-color:transparent; color:#235ca1; padding:5px 4px; }
.path button:first-child:disabled { color:#455f7e; opacity:1; }
form { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,168px),1fr)); gap:12px; padding:16px; margin:12px 0; background:white; border-radius:12px; border:1px solid #dfe8f3; }
form label { display:grid; gap:6px; min-width:0; font-size:13px; }
.buttons { align-self:end; }
form p { grid-column:1/-1; }
p { margin:8px 0; line-height:1.65; }
[role=alert], .notice, .scanning { padding:8px 12px; border-radius:8px; background:#fff5db; color:#855319; }
[role=alert] { background:#ffebeb; color:#ae3030; }
.scanning { background:#e4efff; color:#25599f; }
.stamp, .note { font-size:12px; color:#59718a; margin:14px 0; }
.stamp { justify-content:space-between; gap:3px; }
.storage { display:flex; flex-wrap:wrap; align-items:center; gap:12px 20px; background:#fff; border:1px solid #e0e8f2; padding:14px 18px; margin-bottom:14px; border-radius:12px; }
.storage > div { flex:1; display:grid; gap:4px; font-variant-numeric:tabular-nums; min-width:68px; }
.storage .volume { flex:2 1 202px; }
.storage span { color:#5b7189; font-size:12px; }
.bar { height:5px; border-radius:4px; background:#e4edf7; overflow:hidden; }
.bar i { display:block; height:100%; background:#3e83d3; border-radius:4px; }
.empty { background:white; text-align:center; padding:clamp(28px,7cqw,88px) 20px; color:#59718a; border:1px solid #e0e8f2; border-radius:14px; }
.symbol { display:grid; place-items:center; width:86px; aspect-ratio:1; margin:auto; background:#e9f2ff; border-radius:26px; color:#376bca; }
h3 { color:#25486e; font-size:19px; }
@container (max-width:600px) {
  .analyzer :deep(button), input, select { min-height:44px; }
  input, select { font-size:16px; }
  .host { flex:1 1 70%; }
  .controls button { flex-grow:1; padding-inline:7px; }
  .path b { flex-basis:100%; order:1; }
  .path { gap:4px 8px; }
  .storage { padding:12px; gap:10px 7px; font-size:13px; }
  .storage .volume, .storage button { flex-basis:100%; }
}
</style>
