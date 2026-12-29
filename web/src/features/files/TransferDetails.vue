<script setup lang="ts">
import { ref, shallowRef, watch } from 'vue'
import { fileMessage } from './fileErrors'
import { displayPath, transferRequest, type HostTransfer } from './transfers'

interface Selection { source: string; output?: string; skipped?: boolean; start: number; end: number }
const props = defineProps<{ job: HostTransfer; canLocate: boolean }>()
const emit = defineEmits<{ locate: [path: string] }>()
const expanded = ref(false)
const items = shallowRef<Selection[]>([])
const error = ref('')
// Fetch paths only while expanded. Each root's range follows the normal
// progress snapshots, so chunk updates never reload the whole selection.
watch([expanded, () => props.job.id, () => !!(props.job.total || props.job.skipped)], async ([open], _, cleanup) => {
  error.value = ''
  items.value = []
  if (!open) return
  const request = new AbortController()
  cleanup(() => request.abort())
  try {
    const result = await transferRequest<Selection[]>('transfer-details', { id: props.job.id }, request.signal)
    if (!request.signal.aborted) items.value = result
  } catch (e) {
    if (!request.signal.aborted) error.value = fileMessage(e)
  }
})
function status(item: Selection) {
  if (item.skipped) return '已跳过'
  if (!item.output || props.job.completed < item.start) return '未开始'
  if (item.end <= props.job.completed) return '已完成'
  if (props.job.state === 'paused' || props.job.state === 'failed' || props.job.state === 'canceled') return '未完成'
  return '复制中'
}
</script>

<template>
  <details @toggle="expanded = ($event.target as HTMLDetailsElement).open">
    <summary>项目明细（{{ job.selected }}）</summary>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-else-if="!items.length">正在读取…</p>
    <ul v-else>
      <li v-for="item in items" :key="item.source">
        <div><span>{{ displayPath(item.source) }}</span>
          <button v-if="item.output && job.completed > item.start" :disabled="!canLocate" @click="emit('locate', item.output)">
            {{ displayPath(item.output) }}
          </button>
          <small v-else-if="item.output">{{ displayPath(item.output) }}</small>
        </div>
        <strong>{{ status(item) }}</strong>
      </li>
    </ul>
  </details>
</template>

<style scoped>
details { font-size:13px; margin-top:10px; }
summary { cursor:pointer; color:#205bb3; width:fit-content; }
ul { padding:0; max-height:30vh; overflow:auto; margin:6px 0; }
li { display:flex; align-items:center; gap:10px; justify-content:space-between; padding:8px; border-bottom:1px solid #e7edf4; }
li div { display:grid; min-width:0; }
strong { flex:none; color:#526682; font-size:12px; }
button { text-align:left; background:none; border:0; font:inherit; padding:4px 0; color:#155cb7; cursor:pointer; overflow-wrap:anywhere; }
button:hover { text-decoration:underline; }
button:disabled, small { color:#576c81; cursor:default; }
[role=alert] { color:#af341f; }
</style>
