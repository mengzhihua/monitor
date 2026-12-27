<script setup lang="ts">
import { computed, ref } from 'vue'
import type { ResourceProcess, ResourceSnapshot } from '../../api/appliance/client'
import { bytes } from '../../size'

const props = defineProps<{ snap: ResourceSnapshot }>()
const search = ref('')
const query = computed(() => search.value.trim().toLowerCase())
const preferMemory = ref(false)
const cpu = computed(() => props.snap.processes)
const memory = computed(() => {
  const { memory_pids, memory_only } = props.snap
  if (!memory_pids?.length) return []
  const rows = new Map([...cpu.value, ...memory_only ?? []].map(row => [row.pid, row]))
  return memory_pids.map(pid => rows.get(pid)).filter((row): row is ResourceProcess => !!row)
})
const byMemory = computed(() => memory.value.length > 0 && (preferMemory.value || !cpu.value.length))
function matches(item: ResourceProcess) {
  return (item.name || '未知进程').toLowerCase().includes(query.value) || String(item.pid).includes(query.value)
}
const visible = computed(() => (byMemory.value ? memory.value : cpu.value)
  .map((row, i) => ({ row, rank: i + 1 })).filter(({ row }) => matches(row)))
const otherMatches = computed(() => (byMemory.value ? cpu.value : memory.value).some(matches))
function share(item: ResourceProcess) {
  const total = props.snap.memory_total
  if (item.memory_unavailable || !total || item.memory > total) return ''
  const pct = item.memory / total * 100
  return pct > 0 && pct < 0.1 ? '<0.1%' : pct.toFixed(1) + '%'
}
</script>

<template>
  <section aria-label="进程排名">
    <div class="controls">
      <h3>进程</h3>
      <div v-if="memory.length && cpu.length" class="switch">
        <button type="button" :aria-pressed="!byMemory" @click="preferMemory = false">CPU 排名</button>
        <button type="button" :aria-pressed="byMemory" @click="preferMemory = true">内存排名</button>
      </div>
      <input v-if="cpu.length || memory.length" v-model="search" type="search" placeholder="筛选名称或 PID" aria-label="筛选进程名称或 PID">
    </div>
    <p v-if="!cpu.length && !memory.length" class="empty">暂无可用进程信息</p>
    <template v-else>
      <p class="empty">{{ byMemory ? '按常驻内存（RSS）排序，占比按物理内存计算，共享页可能重复计入。' : '按启动以来的平均 CPU 占用排序，多核合计可超过 100%。' }}仅筛选本榜前 20 名。</p>
      <p v-if="!visible.length" class="empty" role="status">
        当前排名中没有匹配的进程
        <button v-if="otherMatches" type="button" @click="preferMemory = !byMemory">查看{{ byMemory ? ' CPU ' : '内存' }}排名中的匹配项</button>
      </p>
      <ul v-else>
        <li v-for="{ row, rank } in visible" :key="row.pid">
          <span class="rank">{{ rank }}</span>
          <div class="identity"><b>{{ row.name || '未知进程' }}</b><span>PID {{ row.pid }}</span></div>
          <div :class="{ primary: !byMemory }"><span>CPU</span>{{ row.cpu_unavailable ? '—' : row.cpu.toFixed(1) + '%' }}</div>
          <div :class="{ primary: byMemory }"><span>常驻内存</span>{{ row.memory_unavailable ? '—' : bytes(row.memory) }} <small>{{ share(row) }}</small></div>
        </li>
      </ul>
    </template>
  </section>
</template>

<style scoped>
section { margin-top:16px; container-type:inline-size; }
.controls,.switch { display:flex; flex-wrap:wrap; align-items:center; gap:8px; }
.controls h3 { margin:0 6px 0 0; }
.switch { gap:0; }
button,input { font:inherit; font-size:14px; border:1px solid #475569; background:#111e30; color:#cbd5e1; border-radius:7px; padding:8px 10px; }
button { cursor:pointer; }
button:hover { border-color:#5eead4; }
.switch button:first-child { border-radius:7px 0 0 7px; }
.switch button:last-child { border-radius:0 7px 7px 0; }
button[aria-pressed=true] { color:#5eead4; border-color:#2dd4bf; background:#103333; }
input { min-width:0; max-width:100%; margin-left:auto; }
li { display:grid; grid-template-columns:2ch minmax(0,1fr) 110px 170px; gap:6px 14px; align-items:center; font-size:14px; font-variant-numeric:tabular-nums; }
.primary { color:#5eead4; font-weight:600; }
small { color:#a4b8d1; font-weight:400; }
@container (max-width:540px) {
  input { width:100%; }
  li { grid-template-columns:2ch 1fr 1.65fr; column-gap:8px; }
  .rank { grid-row:span 2; }
  .identity { grid-column:span 2; display:flex; gap:4px 10px; flex-wrap:wrap; justify-content:space-between; }
}
</style>
