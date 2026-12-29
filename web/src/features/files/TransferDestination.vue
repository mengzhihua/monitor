<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import AppIcon from '../../components/AppIcon.vue'
import type { NodeInfo } from '../../api/hub/types'
import { send } from '../../api/transport'
import { fileMessage } from './fileErrors'
import { displayPath, findHost, hostID } from './transfers'

const props = defineProps<{ nodes: NodeInfo[]; from: string; initial?: string }>()
const emit = defineEmits<{ choose: [to: string, directory: string]; back: [] }>()
const target = ref<string>()
const directory = ref('.')
const filter = ref('')
const loading = ref(false)
const error = ref('')
const folders = shallowRef<string[]>([])
const visible = ref(100)
const batch = ref(1)
const batches = ref(1)
const partial = ref(false)
const names = new Intl.Collator('zh-CN', { numeric: true })
const matches = (name: string) => name.toLocaleLowerCase().includes(filter.value.trim().toLocaleLowerCase())
const hosts = computed(() => props.nodes.filter(n => hostID(n) !== props.from && matches(n.hostname + ' ' + n.id)))
const host = computed(() => target.value === undefined ? undefined : findHost(props.nodes, target.value))
const results = computed(() => folders.value.filter(matches))
const selectable = computed(() => host.value && host.value.status !== 'offline' && !host.value.replica && !loading.value && !error.value)
let request: AbortController | undefined
function reset() {
  request?.abort()
  filter.value = error.value = ''
  visible.value = 100
  batch.value = batches.value = 1
  partial.value = false
  folders.value = []
  loading.value = false
}
function back() {
  if (target.value === undefined) return emit('back')
  if (directory.value === '.') {
    reset()
    target.value = undefined
  } else void open(target.value, directory.value.split('/').slice(0, -1).join('/') || '.')
}
async function open(id: string, path: string, page = 1) {
  reset()
  target.value = id
  directory.value = path
  loading.value = true
  const current = request = new AbortController()
  try {
    type Entry = { name: string; kind: string }
    type Window = { items: Entry[]; batch: number; batches: number; partial?: boolean; skipped: number }
    const list = await send<Entry[] | Window>('POST', '/api/v1/files/list?node=' + encodeURIComponent(id),
      { path, window: '1', batch: String(page) }, current.signal)
    if (!current.signal.aborted) {
      if (!Array.isArray(list)) {
        batch.value = list.batch
        batches.value = list.batches
        partial.value = !!list.partial || !!list.skipped
      }
      folders.value = (Array.isArray(list) ? list : list.items).filter(item => item.kind === 'folder').map(item => item.name)
        .sort(names.compare)
    }
  } catch (e) {
    if (!current.signal.aborted) error.value = fileMessage(e)
  } finally {
    if (!current.signal.aborted) loading.value = false
  }
}
onMounted(() => { if (props.initial !== undefined) void open(props.initial, '.') })
onBeforeUnmount(() => request?.abort())
</script>

<template>
  <section aria-label="选择目标位置">
    <header>
      <button type="button" aria-label="返回上一级" @click="back"><AppIcon name="arrow-left" /></button>
      <h3 v-if="target === undefined">选择目标主机</h3>
      <div v-else><h3>{{ host?.hostname || '主机不可见' }}</h3><p>{{ displayPath(directory) }}</p></div>
    </header>
    <input v-model="filter" type="search" :aria-label="target === undefined ? '筛选主机' : '筛选文件夹'"
      :placeholder="target === undefined ? '筛选主机' : batches > 1 ? '筛选本批文件夹' : '筛选当前目录中的文件夹'" @keydown.enter.prevent />
    <div class="list">
      <template v-if="target === undefined">
        <button v-for="node in hosts" :key="hostID(node)" type="button" :disabled="node.status === 'offline' || node.replica"
          @click="open(hostID(node), '.')">
          <AppIcon name="server" :size="18" /><span>{{ node.hostname }}</span>
          <small>{{ node.replica ? '其他 Hub' : node.status === 'offline' ? '离线' : node.local ? '本机' : node.os }}</small>
        </button>
        <p v-if="!hosts.length">{{ filter ? '没有匹配的主机' : '没有其他可用主机' }}</p>
      </template>
      <p v-else-if="loading" role="status">正在读取文件夹…</p>
      <p v-else-if="error" role="alert">{{ error }} <button type="button" @click="open(target, directory)">重试</button></p>
      <template v-else>
        <button v-for="name in results.slice(0, visible)" :key="name" type="button"
          @click="open(target, directory === '.' ? name : directory + '/' + name)">
          <AppIcon name="files" :size="18" /><span>{{ name }}</span><AppIcon name="arrow-right" :size="15" />
        </button>
        <button v-if="visible < results.length" type="button" @click="visible += 100">显示更多文件夹</button>
        <p v-if="!results.length">{{ filter ? '没有匹配的文件夹' : batches > 1 ? '本批没有文件夹' : '没有下级文件夹，可以选择当前目录。' }}</p>
      </template>
    </div>
    <nav v-if="target !== undefined && batches > 1" aria-label="文件夹批次">
      <button :disabled="batch === 1" @click="open(target, directory, batch - 1)">上一批</button>
      <span>{{ batch }} / {{ batches }}</span>
      <button :disabled="batch === batches" @click="open(target, directory, batch + 1)">下一批</button>
    </nav>
    <p v-if="partial" role="status">部分项目未列出，请核对目标目录。</p>
    <footer>
      <button type="button" @click="emit('back')">取消</button>
      <button v-if="target !== undefined" type="button" class="primary" :disabled="!selectable"
        @click="emit('choose', target, directory)">选择当前目录</button>
    </footer>
  </section>
</template>

<style scoped>
section { min-width:0; padding:clamp(14px, 4vw, 24px); overflow-wrap:anywhere; }
header, footer, button, nav { display:flex; align-items:center; gap:10px; }
h3, p { margin:0; }
h3 { font-size:17px; }
header { min-height:40px; }
header p { color:#526781; margin-top:3px; max-height:72px; overflow:auto; }
input, button { font:inherit; color:inherit; border:1px solid #d1dce7; border-radius:6px; background:white; padding:8px 12px; }
input { width:100%; box-sizing:border-box; margin:16px 0 9px; }
button { cursor:pointer; }
button:disabled { cursor:default; opacity:.55; }
button:enabled:hover { background:#edf5ff; color:#145ab8; }
button svg, small { flex:none; color:#4178b6; }
small { color:#576b80; }
.list { border:1px solid #e3ebf3; border-radius:8px; height:clamp(130px, 37dvh, 300px); overflow:auto; }
.list > button { width:100%; text-align:left; border:0; border-radius:0; min-height:42px; }
.list > button + button { border-top:1px solid #eaf0f6; }
.list span { flex:1; }
.list p { padding:18px; color:#5b7187; }
.list [role=alert] { color:#a33518; }
nav { justify-content:space-between; margin-top:8px; font-size:12px; }
[role=status] { color:#835005; font-size:13px; margin-top:6px; }
footer { justify-content:flex-end; margin-top:16px; }
button.primary { background:#1964cd; border-color:#1964cd; color:white; }
</style>
