<script setup lang="ts">
import { computed, ref } from 'vue'
import type { ResourceReadings, ResourceSnapshot } from '../../api/appliance/client'
import { isFresh } from '../../hardware'
import { bytes } from '../../size'

const props = defineProps<{
  kind: 'disk' | 'net'
  items: ResourceSnapshot['disks'] | ResourceSnapshot['networks']
  sample: ResourceReadings
  now: number
}>()
const open = defineModel<boolean>('open', { required: true })
const activeOnly = ref(false)
const disk = props.kind === 'disk'
const labels = disk ? ['读取', '写入'] : ['接收', '发送']
const available = computed(() => props.items.some(item => item.has_rate))
const time = new Intl.DateTimeFormat('zh-CN', { timeStyle: 'medium', hour12: false })

// Disk charts use KiB/s, network charts use decimal kilobits/s. The second
// series is plotted below zero. Never turn a missing direction into zero.
function rate(value: number | undefined, sign: number) {
  if (value == null) return
  const n = sign * value * (disk ? 1024 : 125)
  if (Number.isFinite(n) && n >= 0) return n
}
function speed(n?: number) {
  if (n == null) return '—'
  if (n > 0 && n < 1) return '<1 B/s'
  return bytes(n < 1024 ? Math.round(n) : n) + '/s'
}
const rows = computed(() => props.items.map(item => {
  const reading = item.has_rate ? props.sample.readings?.[props.kind + '.' + item.name] : undefined
  const fresh = isFresh(reading, props.now, props.sample.update_every)
  const values = fresh ? reading?.values : undefined
  const first = rate(values?.[disk ? 'reads' : 'received'], 1)
  const second = rate(values?.[disk ? 'writes' : 'sent'], -1)
  let state = item.has_rate ? '暂无速率' : '仅累计量'
  if (reading && !fresh) state = '数据过期'
  else if (reading && (first != null || second != null)) state = '采样 ' + time.format(reading.at * 1000)
  return {
    name: item.name, state, active: !!first || !!second, rates: [first, second],
    totals: 'read' in item ? [item.read, item.write] : [item.recv, item.sent],
  }
}))
const visible = computed(() => available.value && activeOnly.value ? rows.value.filter(row => row.active) : rows.value)
</script>

<template>
  <details v-show="items.length" :open="open" @toggle="open = ($event.target as HTMLDetailsElement).open">
    <summary><h3>{{ disk ? '磁盘' : '网络' }}</h3> · {{ items.length }}</summary>
    <template v-if="open">
      <label v-if="available"><input type="checkbox" v-model="activeOnly">只看有传输的{{ disk ? '磁盘' : '网卡' }}</label>
      <p v-if="!visible.length" class="empty">当前没有速率大于零的样本</p>
      <ul v-else>
        <li v-for="row in visible" :key="row.name">
          <div><b>{{ row.name }}</b><span>{{ row.state }}</span></div>
          <div v-for="(label, i) in labels" :key="label">
            <strong v-if="available" :class="{ active: row.rates[i] }">{{ label }} {{ speed(row.rates[i]) }}</strong>
            <span>{{ available ? '累计' : label }} {{ bytes(row.totals[i]) }}</span>
          </div>
        </li>
      </ul>
    </template>
  </details>
</template>

<style scoped>
summary { cursor:pointer; padding:11px 2px; border-bottom:1px solid #334155; }
summary h3 { display:inline; }
summary::marker,.active { color:#5eead4; }
label { display:inline-flex; align-items:center; gap:6px; margin-top:10px; font-size:14px; cursor:pointer; }
input { accent-color:#5eead4; margin:0; width:16px; height:16px; }
details { container-type:inline-size; }
li { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:6px 12px; font-variant-numeric:tabular-nums; font-size:14px; }
strong { font-weight:500; }
@container (max-width:510px) {
  li { grid-template-columns:repeat(2,minmax(0,1fr)); }
  li > div:first-child { grid-column:1/-1; display:flex; justify-content:space-between; flex-wrap:wrap; gap:4px; }
}
</style>
