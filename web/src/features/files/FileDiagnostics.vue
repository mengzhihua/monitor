<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { auth } from '../../api/auth'
import { ApiError, send } from '../../api/transport'
import { fileMessage } from './fileErrors'
import type { NodeInfo } from '../../api/hub/types'

const props = defineProps<{ nodes: NodeInfo[]; location?: { nodeID: string; path: string } }>()
const modes = {
  connection: '连接检查',
  directory: '根目录读取',
  transfer: '48 KiB 传输校验',
  path: '指定目录读取',
} as const
type Entry = { ts: number; target?: string; status: number; note?: string; duration_ms: number }
const node = ref(props.location?.nodeID ?? '')
const path = ref(props.location?.path ?? '.')
const mode = ref<keyof typeof modes>(props.location ? 'path' : 'connection')
const selected = computed(() => props.nodes.find(n => n.id === node.value))
const busy = ref(false)
const historyBusy = ref(false)
const result = ref('')
const historyHost = ref(props.location ? props.location.nodeID || 'local' : '')
const failuresOnly = ref(false)
const historyError = ref('')
const enabled = ref(true)
const entries = ref<Entry[]>([])
let diagnosticRequest: AbortController | undefined
let historyRequest: AbortController | undefined
let historyURL = ''
const unsubscribe = auth.onChange(() => {
  diagnosticRequest?.abort()
  node.value = historyHost.value = historyURL = ''
  path.value = '.'
  mode.value = 'connection'
  failuresOnly.value = false
  busy.value = false
  result.value = ''
  historyRequest?.abort()
  historyBusy.value = false
  historyError.value = ''
  entries.value = []
  enabled.value = true
})
onBeforeUnmount(() => {
  unsubscribe()
  diagnosticRequest?.abort()
  historyRequest?.abort()
})
function label(id?: string) {
  return props.nodes.find(n => id === 'local' ? n.local : n.id === id)?.hostname || id || '本机'
}
function detail(entry: Entry) {
  const [key, note] = (entry.note ?? '').split(' · ')
  return key && key in modes ? modes[key as keyof typeof modes] + ' · ' + note : '诊断请求'
}
async function history() {
  const token = auth.token
  historyRequest?.abort()
  const request = new AbortController()
  historyRequest = request
  historyBusy.value = true
  historyError.value = ''
  const query = new URLSearchParams()
  if (historyHost.value) query.set('target', historyHost.value)
  if (failuresOnly.value) query.set('failed', '1')
  const url = '/api/v1/files/diagnostic-history' + (query.size ? '?' + query : '')
  if (historyURL !== url) entries.value = []
  historyURL = url
  try {
    const data = await send<{ enabled: boolean; entries: Entry[] | null }>('POST', url, {}, request.signal)
    if (request.signal.aborted || token !== auth.token) return
    entries.value = data.enabled ? data.entries ?? [] : []
    enabled.value = data.enabled
  } catch (e) {
    if (request.signal.aborted || token !== auth.token) return
    if (!(e instanceof ApiError) || (e.status !== 0 && e.status < 500)) entries.value = []
    historyError.value = fileMessage(e)
  }
  finally { if (!request.signal.aborted) historyBusy.value = false }
}
async function run() {
  const token = auth.token
  if (!selected.value || busy.value) return
  const request = new AbortController()
  diagnosticRequest = request
  busy.value = true
  const title = selected.value.hostname + ' · ' + modes[mode.value]
  result.value = ''
  try {
    const data = await send<{ result: string; duration_ms: number }>('POST',
      '/api/v1/files/diagnose?node=' + encodeURIComponent(selected.value.local ? '' : node.value),
      mode.value === 'path' ? { mode: 'path', path: path.value } : { mode: mode.value }, request.signal)
    if (request.signal.aborted || token !== auth.token) return
    result.value = title + ' · ' + data.result + '（' + data.duration_ms + ' ms）'
  } catch (e) { if (!request.signal.aborted && token === auth.token) result.value = title + ' · ' + fileMessage(e) }
  finally {
    if (!request.signal.aborted) {
      busy.value = false
      void history()
    }
  }
}
onMounted(history)
</script>
<template>
  <section class="diagnostics" aria-label="文件诊断">
    <h3>文件诊断</h3>
    <form @submit.prevent="run">
      <label>目标主机<select v-model="node" :disabled="busy" @change="path = '.'; result = ''">
        <option v-for="host in nodes" :key="host.id" :value="host.id">{{ host.hostname }}{{ host.status === 'offline' ? '（离线）' : '' }}</option>
      </select></label>
      <label>诊断模式<select v-model="mode" :disabled="busy">
        <option v-for="(text, key) in modes" :key="key" :value="key">{{ text }}</option>
      </select></label>
      <label v-if="mode === 'path'">相对路径<input v-model="path" required :disabled="busy" placeholder="例如 reports/本周，根目录填 ." /></label>
      <button :disabled="!selected || busy">{{ busy ? '诊断中…' : '运行诊断' }}</button>
    </form>
    <p v-if="result" role="status">{{ result }}</p>
    <header><h3>我的诊断日志</h3><button :disabled="historyBusy" @click="history">刷新日志</button></header>
    <div v-if="enabled" class="log-filters" role="group" aria-label="筛选诊断日志">
      <label>日志主机<select v-model="historyHost" @change="history">
        <option value="">全部主机</option>
        <option v-for="host in nodes" :key="host.id" :value="host.local ? 'local' : host.id">{{ host.hostname }}</option>
      </select></label>
      <label class="failure-filter"><input v-model="failuresOnly" type="checkbox" @change="history" />仅看失败</label>
    </div>
    <p v-if="historyError" role="alert">日志刷新失败。{{ entries.length ? '下方显示上次读取的记录。' : '' }}{{ historyError }}</p>
    <p v-else-if="!enabled">审计日志未启用，可在 Hub 运行日志中查看诊断结果。</p>
    <p v-else-if="!entries.length">{{ historyBusy ? '读取中…' : historyHost || failuresOnly ? '没有符合筛选条件的诊断记录' : '暂无诊断记录' }}</p>
    <ol v-if="entries.length" :aria-busy="historyBusy">
      <li v-for="(entry, i) in entries" :key="i">
        <strong>{{ entry.status === 200 ? '通过' : '失败' }} · {{ label(entry.target) }}</strong>
        <span>{{ detail(entry) }}</span>
        <small>{{ new Date(entry.ts * 1000).toLocaleString() }} · HTTP {{ entry.status }} · {{ entry.duration_ms }} ms</small>
      </li>
    </ol>
  </section>
</template>
<style scoped>
.diagnostics { flex: 1; overflow: auto; padding: clamp(18px, 3vw, 42px); background: #fbfcfe; color: #21374b; }
form, header, .log-filters { display: flex; align-items: end; flex-wrap: wrap; gap: 12px; }
label, li { display: grid; gap: 5px; min-width: 0; }
select, input, button { padding: 7px 10px; max-width: 100%; border: 1px solid #becdda; border-radius: 6px; background: white; color: inherit; }
form button { background: #215eaf; color: white; }
.failure-filter { display: flex; align-items: center; padding-block: 7px; }
header { align-items: center; margin-top: 22px; }
ol { list-style: none; padding: 0; }
li { padding: 10px 0; border-bottom: 1px solid #dce4ec; overflow-wrap: anywhere; }
small { color: #506577; }
</style>
