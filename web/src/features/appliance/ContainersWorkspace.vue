<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { applianceApi, type ContainerInfo, type ContainerPort, type ContainerSnapshot } from '../../api/appliance/client'
import { auth } from '../../api/auth'
import { ApiError } from '../../api/transport'
import AppIcon from '../../components/AppIcon.vue'
import type { DesktopFiles } from '../workspace/contracts'

type Action = 'start' | 'stop' | 'restart'
const props = defineProps<{ desktopFiles?: DesktopFiles; visible?: boolean }>()
defineEmits<{ close: [] }>()
const snap = shallowRef<ContainerSnapshot>()
const error = ref('')
const search = ref('')
const project = ref('')
const state = ref('全部')
const loading = ref(false)
const acting = ref('')
const active = computed(() => !props.desktopFiles || props.visible)
const busy = computed(() => loading.value || !!acting.value)
const actions = { start: '启动', stop: '停止', restart: '重启' }
const labels: Record<string, string> = {
  running: '运行中', created: '已创建', exited: '已停止', stopped: '已停止',
  paused: '已暂停', restarting: '重启中', removing: '删除中', dead: '异常',
}
const list = computed(() => snap.value?.containers ?? [])
const projects = computed(() => [...new Set(list.value.flatMap(item => item.project || []))].sort())
function group(item: ContainerInfo) {
  if (item.state === 'running') return '运行中'
  return ['created', 'stopped', 'exited'].includes(item.state) ? '未运行' : '其他'
}
function portText(port: ContainerPort) {
  const target = port.container + '/' + port.protocol
  if (!port.host) return target
  const address = port.address?.includes(':') ? '[' + port.address + ']' : port.address
  return (address ? address + ':' : '') + port.host + ' → ' + target
}
const folder = computed(() => props.desktopFiles?.folder?.path)
const relatedOnly = ref(false)
// A parent directory can contain a bind. A bind can also cover the current
// directory. Match only complete segments of an authorized, root-relative path.
const related = computed(() => {
  const dir = folder.value
  if (!dir) return new Set<string>()
  return new Set(list.value.filter(item => item.mounts?.some(({ file_path: path }) =>
    path && (dir === '.' || path === '.' || path === dir || path.startsWith(dir + '/') || dir.startsWith(path + '/')),
  )).map(item => item.id))
})
function resetFilters() {
  search.value = project.value = ''
  state.value = '全部'
  relatedOnly.value = false
}
watch(() => props.desktopFiles?.folder, resetFilters)
const matching = computed(() => {
  const needle = search.value.trim().toLowerCase()
  return list.value.filter(item => {
    if (relatedOnly.value && !related.value.has(item.id)) return false
    if (project.value && item.project !== project.value) return false
    return !needle || [item.id, item.name, item.image, item.project, item.service,
      ...(item.ports?.map(portText) ?? []), ...(item.mounts?.flatMap(m => [m.target, m.file_path]) ?? []),
    ].some(text => text?.toLowerCase().includes(needle))
  })
})
const filters = computed(() => ['全部', '运行中', '未运行', '其他'].map(name => ({
  name, count: name === '全部' ? matching.value.length : matching.value.filter(item => group(item) === name).length,
})))
const shown = computed(() => state.value === '全部' ? matching.value : matching.value.filter(item => group(item) === state.value))
let current: AbortController | undefined
function invalidate() {
  current?.abort()
  loading.value = false
  acting.value = ''
  resetFilters()
  snap.value = undefined
  error.value = '登录状态或权限已变化，请重新验证后刷新。'
}
function failed(reason: unknown) {
  if (reason instanceof ApiError && [401, 403].includes(reason.status)) invalidate()
  else error.value = (reason instanceof Error ? reason.message : '容器请求失败') + ' 请刷新列表核对最新状态。'
}
async function refresh() {
  if (busy.value || !active.value) return
  const { signal } = current = new AbortController()
  loading.value = true
  try {
    const data = await applianceApi.containers(signal)
    if (signal.aborted) return
    snap.value = data
    if (data.available && !projects.value.includes(project.value)) project.value = ''
    error.value = ''
  } catch (reason) {
    if (!signal.aborted) failed(reason)
  } finally {
    if (!signal.aborted) loading.value = false
  }
}
function allowed(item: ContainerInfo, action: Action) {
  return action === 'start' ? group(item) === '未运行' : item.state === 'running'
}
async function act(item: ContainerInfo, action: Action) {
  if (busy.value || error.value || !active.value || !allowed(item, action)) return
  if (!window.confirm('确认' + actions[action] + '本机容器「' + item.name + '」(' + item.id + ')？')) return
  const { signal } = current = new AbortController()
  acting.value = item.id
  try {
    await applianceApi.containerAction(item.id, action, signal)
  } catch (reason) {
    if (!signal.aborted) failed(reason)
    return
  } finally {
    if (!signal.aborted) acting.value = ''
  }
  if (!signal.aborted) await refresh()
}
const unsubscribe = auth.onChange(invalidate)
watch(active, visible => {
  if (visible) void refresh()
  else if (loading.value) { current?.abort(); loading.value = false }
}, { immediate: true })
onBeforeUnmount(() => { unsubscribe(); current?.abort() })
defineExpose({ canLeave: () => !acting.value })
</script>

<template>
  <section class="appliance" aria-label="本机容器" :aria-busy="busy">
    <header>
      <h2><AppIcon name="containers" :size="23" />{{ desktopFiles ? 'Docker 容器' : '容器' }}</h2>
      <button :disabled="busy" @click="refresh"><AppIcon name="refresh" :size="16" />{{ loading ? '刷新中' : '刷新' }}</button>
    </header>
    <p>管理本机 Docker 或 Podman 容器。{{ desktopFiles ? '授权目录内的绑定挂载可在文件管理中定位。' : '' }}</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <div v-if="snap && !snap.available" class="warning" role="status">
      <strong>容器运行时不可用</strong>
      <p>请检查本机 Docker 或 Podman 是否已启动，并确认监控服务可以访问对应的套接字。恢复后点击「刷新」。</p>
      <details v-if="snap.reason"><summary>查看连接详情</summary>{{ snap.reason }}</details>
    </div>
    <p v-else-if="snap && !list.length" role="status">当前没有容器。</p>
    <template v-else-if="snap">
      <div class="filters">
        <input v-model="search" type="search" placeholder="搜索名称、镜像、端口或挂载" aria-label="搜索容器" />
        <select v-if="projects.length" v-model="project" aria-label="Compose 项目">
          <option value="">全部项目</option>
          <option v-for="name in projects" :key="name">{{ name }}</option>
        </select>
      </div>
      <div v-if="folder" class="line related">
        <span>目录 /{{ folder === '.' ? '' : folder }}</span>
        <button :aria-pressed="relatedOnly" title="仅显示挂载此目录、上级目录或其内容的容器"
          @click="relatedOnly = !relatedOnly">仅关联容器 {{ related.size }}</button>
      </div>
      <div class="states" role="group" aria-label="容器状态">
        <button v-for="filter in filters" :key="filter.name" :aria-pressed="state === filter.name"
          @click="state = filter.name">{{ filter.name }} {{ filter.count }}</button>
      </div>
      <p v-if="!shown.length" role="status">没有匹配的容器。<button @click="resetFilters">清除筛选</button></p>
      <article v-for="item in shown" :key="item.id" :aria-label="item.name">
        <div class="row">
          <div class="summary">
            <div class="line">
              <strong>{{ item.name }}</strong>
              <span v-if="related.has(item.id)" class="badge">目录关联</span>
              <span :class="{ live: item.state === 'running' }" class="badge">{{ labels[item.state] || item.state }}</span>
              <small>{{ item.status }}</small>
            </div>
            <span>{{ item.image }}</span>
            <small v-if="item.project || item.service">项目 {{ item.project || '—' }} · 服务 {{ item.service || '—' }}</small>
          </div>
          <div class="line">
            <template v-for="(label, action) in actions" :key="action">
              <button v-if="allowed(item, action)" :disabled="busy || !!error" @click="act(item, action)">{{ label }}</button>
            </template>
            <span v-if="acting === item.id" role="status">正在执行…</span>
          </div>
        </div>
        <details>
          <summary>详情 · {{ item.ports?.length || 0 }} 个端口 · {{ item.mounts?.length || 0 }} 个挂载</summary>
          <small>ID {{ item.id }}<template v-if="item.created"> · 创建于 {{ new Date(item.created * 1000).toLocaleString() }}</template></small>
          <div v-if="item.ports?.length" class="line ports">
            <code v-for="(port, i) in item.ports" :key="i">{{ portText(port) }}</code>
          </div>
          <div v-for="(mount, i) in item.mounts" :key="i" class="row mount">
            <div>
              <b>{{ mount.target }}</b> · {{ mount.type }} · {{ mount.read_only ? '只读' : '读写' }}
              <small v-if="desktopFiles && mount.file_path">文件管理 /{{ mount.file_path === '.' ? '' : mount.file_path }}</small>
            </div>
            <button v-if="desktopFiles && mount.file_path" :disabled="!desktopFiles.available || busy || !!error"
              @click="desktopFiles.open(mount.file_path, mount.file_path !== '.')">定位挂载</button>
          </div>
        </details>
      </article>
    </template>
  </section>
</template>

<style scoped>
.appliance { color:#d5e2f3; overflow-wrap:anywhere; container-type:inline-size; }
header,h2,.row,.line,.states,.filters,button { display:flex; align-items:center; gap:8px; flex-wrap:wrap; }
header,.row { justify-content:space-between; }
h2 { margin:0; font-size:20px; }
p,small { color:#9bafc7; font-size:13px; display:block; line-height:1.6; }
select,input,button { max-width:100%; min-width:0; border:1px solid #40516b; border-radius:8px; background:#111e30; color:#dae7f8; font:inherit; padding:8px 12px; }
input { flex:1 1 230px; }
button,summary,select { cursor:pointer; }
button:hover:not(:disabled),button[aria-pressed=true] { border-color:#47dcca; color:#99f6e4; background:#133439; }
button:disabled { opacity:.45; cursor:default; }
.related { margin-top:10px; color:#aac4e5; font-size:13px; }
.states { margin:12px 0 16px; }
.states button { font-size:13px; }
article { margin-top:10px; border-radius:12px; border:1px solid #30425a; background:#101d30; padding:14px 16px 6px; }
.summary { display:grid; gap:5px; min-width:0; }
strong { font-size:16px; color:#f1f5f9; }
.badge,code { font-size:12px; color:#c6d7eb; background:#263854; padding:3px 8px; border-radius:6px; }
.live { color:#82edd7; background:#143e40; }
summary { padding:12px 0; color:#93c5fd; font-size:13px; }
.ports { margin:10px 0; }
.mount { margin-top:8px; padding:10px 0; border-top:1px solid #2a3951; }
.error { color:#fca5a5; } .warning { color:#fcd34d; background:#392d1e; border:1px solid #704c27; border-radius:10px; padding:16px; }
.warning p { margin-bottom:0; color:#fbe6b4; }
@container (max-width:510px) {
  select { width:100%; }
  .states { display:grid; grid-template-columns:1fr 1fr; }
  button { justify-content:center; min-height:40px; }
  article { padding:12px 12px 4px; }
}
</style>
