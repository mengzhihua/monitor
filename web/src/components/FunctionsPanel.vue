<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { usePolling } from '../polling'
import { pageVisible } from '../visibility'
import type { FunctionInfo, FunctionTable } from '../api/monitoring/types'
import { monitoringApi } from '../api/monitoring/client'
import { auth } from '../api/auth'
import { functionRequest, isPluginFunction, pluginRequestTimeout } from '../features/functions/model/functionPolicy'

const props = defineProps<{ functions: FunctionInfo[]; memoryBytes?: number }>()
const emit = defineEmits<{ close: [] }>()

const selected = ref(props.functions[0]?.name ?? '')
const current = computed(() => props.functions.find(item => item.name === selected.value))
const onDemand = computed(() => isPluginFunction(selected.value))
const processView = computed(() => selected.value === 'processes')
const paused = ref(false)
const sort = ref('cpu')
const processOrders = [{ id: 'cpu', label: 'CPU' }, { id: 'rss', label: '常驻内存' }, { id: 'threads', label: '线程数' }]
const headers: Record<string, string> = { pid: 'PID', ppid: '父 PID', name: '进程名', group: '分组', cpu: 'CPU', rss: '常驻内存', threads: '线程数', cmdline: '命令行' }
const filter = ref('')
const table = shallowRef<FunctionTable | null>(null)
const raw = ref('')
const error = ref('')
const updated = ref(0)
const busy = ref(false)
let manualRequest: AbortController | undefined
let disposed = false

function clearResult() { table.value = null; raw.value = ''; updated.value = 0 }
function cancelExecution() {
  manualRequest?.abort()
  manualRequest = undefined
  busy.value = false
}

function isTable(v: unknown): v is FunctionTable {
  return !!v && typeof v === 'object' && Array.isArray((v as FunctionTable).columns) && Array.isArray((v as FunctionTable).rows)
}

async function load(signal: AbortSignal, explicit = false) {
  if (processView.value && paused.value) return
  const request = functionRequest(selected.value, sort.value, explicit)
  if (!request) return
  const token = auth.token
  // Reading storage may itself publish a credential change and cancel this request.
  if (disposed || signal.aborted) return
  const currentRequest = () => !disposed && !signal.aborted && selected.value === request.name && token === auth.token
  try {
    const r = await monitoringApi.function(request.name, request.args, signal)
    if (!currentRequest()) return
    if (isTable(r.result)) {
      table.value = r.result
      raw.value = ''
    } else {
      table.value = null
      raw.value = JSON.stringify(r.result, null, 2)
    }
    updated.value = processView.value && table.value?.collected_at || r.time
    error.value = ''
  } catch (e) {
    if (!currentRequest()) return
    clearResult()
    error.value = (e as Error).message
  }
}

async function execute() {
  if (disposed || busy.value || !current.value || !onDemand.value || !pageVisible.value) return
  const controller = manualRequest = new AbortController()
  busy.value = true
  clearResult()
  error.value = ''
  let expired = false
  const deadline = window.setTimeout(() => { expired = true; controller.abort() }, pluginRequestTimeout(current.value))
  try { await load(controller.signal, true) }
  finally {
    window.clearTimeout(deadline)
    if (manualRequest === controller) {
      manualRequest = undefined
      busy.value = false
      if (expired) error.value = '插件函数执行超时，结果未确认；请核对插件状态后再决定是否重新执行。'
    }
  }
}

const rows = computed(() => {
  if (!table.value) return []
  const q = filter.value.trim().toLowerCase()
  let list = table.value.rows
  if (q) list = list.filter((r) => Object.values(r).some((v) => String(v).toLowerCase().includes(q)))
  const col = sort.value
  if (col && list.length && typeof list[0]![col] === 'number') {
    const direction = processView.value && col === 'pid' ? 1 : -1
    list = [...list].sort((a, b) => direction * (Number(a[col] ?? 0) - Number(b[col] ?? 0)))
  }
  return list
})

function fmt(col: string, v: unknown): string {
  if (v === null || v === undefined) return ''
  if (typeof v !== 'number') return String(v)
  if (col === 'rss' || col === 'memory') return v >= 1 << 30 ? (v / (1 << 30)).toFixed(2) + ' GiB' : (v / (1 << 20)).toFixed(1) + ' MiB'
  if (col === 'cpu') return v.toFixed(1) + '%'
  if (col === 'time' || col === 'rtt' || col === 'latency') return v.toFixed(1) + ' ms'
  return Number.isInteger(v) ? String(v) : v.toFixed(2)
}

function sortable(col: string) {
  const row = table.value?.rows[0]
  return !!row && typeof row[col] === 'number'
}

function rssShare(bytes: unknown) {
  if (!props.memoryBytes || typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes < 0) return ''
  const percent = 100 * bytes / props.memoryBytes
  return percent > 0 && percent < .1 ? '<0.1%' : percent.toFixed(1) + '%'
}

function togglePause() {
  paused.value = !paused.value
  // Abort any in-flight poll before the operator inspects the frozen snapshot.
  void refresh()
}
const refresh = usePolling(load, () => onDemand.value || paused.value ? 0 : 2000)
const unsubscribeAuth = auth.onChange(() => {
  paused.value = false
  filter.value = ''
  cancelExecution()
  clearResult()
  error.value = ''
  void refresh()
})
watch(selected, () => {
  paused.value = false
  filter.value = ''
  cancelExecution()
  clearResult()
  error.value = ''
  void refresh()
}, { flush: 'sync' })
watch(sort, () => { if (!onDemand.value && !paused.value) void refresh() })
watch(() => props.functions, functions => {
  if (!functions.some(fn => fn.name === selected.value)) selected.value = functions[0]?.name ?? ''
})
onBeforeUnmount(() => { disposed = true; unsubscribeAuth(); cancelExecution() })
</script>

<template>
  <section class="panel" aria-label="函数与诊断">
    <div class="head">
      <h3>
        {{ processView ? '进程资源' : 'Functions' }}
        <select v-model="selected" aria-label="选择函数">
          <option v-for="f in functions" :key="f.name" :value="f.name" :title="f.help">{{ f.name }}</option>
        </select>
        <small v-if="table">{{ rows.length }} / {{ table.total }}</small>
        <small v-if="updated"> · {{ new Date(updated * 1000).toLocaleTimeString() }}</small>
      </h3>
      <button v-if="onDemand" type="button" :disabled="busy || !current || !pageVisible" @click="execute">{{ busy ? '执行中…' : updated ? '再执行' : '执行' }}</button>
      <input v-model="filter" placeholder="筛选…" aria-label="筛选函数结果" />
      <button class="x" @click="emit('close')" title="关闭">×</button>
    </div>
    <div v-if="processView && table" class="process-tools">
      <div role="group" aria-label="进程排序">
        <button v-for="order in processOrders.filter(o => table?.columns.includes(o.id))" :key="order.id" type="button"
          :aria-pressed="sort === order.id" @click="sort = order.id">{{ order.label }} ↓</button>
        <button type="button" class="pause" :aria-pressed="paused" @click="togglePause">{{ paused ? '继续刷新' : '暂停刷新' }}</button>
      </div>
      <p class="dim">{{ paused ? '已暂停，排序和筛选仅作用于当前快照。' : '每 2 秒刷新，筛选仅作用于已返回的进程。' }}CPU 按单核计，可能超过 100%。<template v-if="memoryBytes">内存百分比按主机物理内存计算。</template></p>
    </div>
    <p v-else-if="current?.help" class="dim">{{ current.help }}</p>
    <p v-if="onDemand" class="dim">插件函数仅在点击“执行”时调用；排序和返回页面不会再次执行。</p>
    <p v-if="busy" role="status">正在执行插件函数…</p>
    <div v-if="error" class="err" role="alert">{{ error }}</div>
    <div v-if="table" class="scroll">
      <table>
        <thead>
          <tr>
            <th v-for="c in table.columns" :key="c" :class="{ num: typeof table.rows[0]?.[c] === 'number', sortable: sortable(c), on: sort === c }"
              :aria-sort="sortable(c) && sort === c ? (processView && c === 'pid' ? 'ascending' : 'descending') : undefined"
              :tabindex="sortable(c) ? 0 : undefined" @keydown.enter.prevent="sortable(c) && (sort = c)"
              @keydown.space.prevent="sortable(c) && (sort = c)"
              @click="sortable(c) && (sort = c)">{{ processView && Object.hasOwn(headers, c) ? headers[c] : c }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(r, i) in rows" :key="(r.pid as number) ?? i">
            <td v-for="c in table.columns" :key="c" :class="{ num: typeof r[c] === 'number', cmd: c === 'cmdline' }" :title="String(r[c] ?? '')">
              {{ fmt(c, r[c]) }}
              <small v-if="processView && c === 'rss' && rssShare(r[c])" class="rss-share">{{ rssShare(r[c]) }}</small>
            </td>
          </tr>
          <tr v-if="!rows.length"><td :colspan="table.columns.length" class="dim">无数据</td></tr>
        </tbody>
      </table>
    </div>
    <pre v-else-if="raw">{{ raw }}</pre>
  </section>
</template>

<style scoped>
.panel { background: #0f172a; border: 1px solid #334155; border-radius: 8px; padding: 12px 14px; margin-bottom: 14px; font-size: 13px; }
.head { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; margin-bottom: 8px; }
h3 { margin: 0; font-size: 14px; flex: 1; min-width: 0; display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
h3 small { color: #64748b; font-weight: 400; }
select, input, button:not(.x) { background: #1e293b; color: #e2e8f0; border: 1px solid #334155; border-radius: 6px; padding: 3px 6px; font-size: 12px; }
select { max-width:100%; }button:disabled { opacity:.5; cursor:default; }
.x { background: none; border: none; color: #94a3b8; font-size: 18px; cursor: pointer; }
.err { color: #fca5a5; margin-bottom: 8px; }
.process-tools { margin:12px 0; }
.process-tools [role=group] { display:flex; flex-wrap:wrap; gap:7px; }
.process-tools button { padding:7px 10px; cursor:pointer; }
.process-tools .pause { margin-left:auto; }
.process-tools button[aria-pressed=true] { background:#123936; border-color:#3f9d90; color:#8af3dc; }
.process-tools .pause[aria-pressed=true] { color:#fde68a; border-color:#ae853e; background:#3e3320; }
.process-tools p { margin:9px 0 0; font-size:12px; line-height:1.7; }
.rss-share { margin-left:5px; color:#7dd3fc; font-size:11px; }
th:focus-visible, button:focus-visible { outline:2px solid #5eead4; outline-offset:-2px; }
.scroll { max-height:min(62vh,680px); overflow:auto; }
.process-tools ~ .scroll td { padding-block:7px; }
tbody tr:hover { background:#162a42; }
@media (max-width:760px) {
  .head h3 { flex-basis:100%; }
  .head input { min-width:0; flex:1; font-size:16px; min-height:38px; }
  .process-tools button { min-height:40px; padding:5px 8px; }
}
table { width: 100%; border-collapse: collapse; }
th { text-align: left; color: #64748b; font-weight: 500; font-size: 11px; padding: 4px 6px; border-bottom: 1px solid #1e293b; position: sticky; top: 0; background: #0f172a; white-space: nowrap; }
th.sortable { cursor: pointer; }
th.on { color: #e2e8f0; }
td { padding: 3px 6px; border-bottom: 1px solid #111827; white-space: nowrap; }
.num { text-align: right; font-variant-numeric: tabular-nums; }
.cmd { max-width: 420px; overflow: hidden; text-overflow: ellipsis; color: #94a3b8; }
.dim, h3 small, th { color: #9aaec6; }
pre { margin: 0; max-height: 420px; overflow: auto; font-size: 12px; }
@media (max-width: 760px) { .cmd { display: none; } }
</style>
