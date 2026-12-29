<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { applianceApi, type ResourceIOGroup, type ResourceReadings, type ResourceSnapshot } from '../../api/appliance/client'
import { auth } from '../../api/auth'
import { ApiError } from '../../api/transport'
import HardwarePanel from '../../components/HardwarePanel.vue'
import { clockID, isFresh, powerID, tempID } from '../../hardware'
import { usePolling } from '../../polling'
import { useHardwareClock } from '../../useHardwareClock'
import { pageVisible } from '../../visibility'
import { bytes } from '../../size'
import ResourceIO from './ResourceIO.vue'

const props = withDefaults(defineProps<{ snap: ResourceSnapshot; busy: boolean; visible?: boolean }>(), { visible: true })
const emit = defineEmits<{ denied: [] }>()
const sample = shallowRef<ResourceReadings>(props.snap)
const paused = ref(false)
const interrupted = ref(false)
const diskOpen = ref(false)
const netOpen = ref(false)
const io = computed<ResourceIOGroup>(() => {
  const disk = diskOpen.value && props.snap.disks.some(d => d.has_rate)
  const net = netOpen.value && props.snap.networks.some(n => n.has_rate)
  return disk && net ? 'both' : disk ? 'disk' : net ? 'net' : ''
})
// An I/O-only host starts polling when a group opens. A live response with
// update_every=0 stops polling if collectors were disabled on restart.
const supported = computed(() => !!props.snap.captured_at && (props.snap.update_every !== 0 || !!io.value)
  && (sample.value === props.snap || sample.value.update_every !== 0))
const enabled = computed(() => props.visible && supported.value && !props.busy && !paused.value)
const seconds = computed(() => Math.max(3, Math.min(30, sample.value.update_every || 1)))
const clock = useHardwareClock()
// Measure sample age against the server clock, including when updates are paused.
const received = ref(Math.floor(Date.now() / 1000))
const now = computed(() => sample.value.captured_at
  ? sample.value.captured_at + Math.max(0, clock.value - received.value) : clock.value)
function accept(data: ResourceReadings) {
  sample.value = data
  received.value = Math.floor(Date.now() / 1000)
  interrupted.value = false
}

// The initial inventory and each manual refresh already contain a sample.
let skip = pageVisible.value
const refresh = usePolling(async signal => {
  if (!enabled.value) return
  if (skip) { skip = false; return }
  const base = props.snap
  const token = auth.token
  try {
    const next = await applianceApi.resourceReadings(signal, io.value)
    if (signal.aborted || base !== props.snap || token !== auth.token) return
    if (!next.captured_at || next.captured_at < (sample.value.captured_at || 0)) {
      interrupted.value = true
      return
    }
    accept(next)
  } catch (error) {
    if (signal.aborted || base !== props.snap || token !== auth.token) return
    if (error instanceof ApiError && [401, 403].includes(error.status)) emit('denied')
    else interrupted.value = true
  }
}, () => enabled.value ? 1000 * Math.max(seconds.value, interrupted.value ? 10 : 0) : 0)
watch(() => props.snap, accept)
watch([() => props.snap, enabled, io], ([snap, active, group], [previous, wasActive, oldGroup]) => {
  // Cancel an obsolete request on collapse without sending an extra one.
  // A new inventory already contains all readings except open device rates.
  skip = active && pageVisible.value && !group && (snap !== previous || (wasActive && !!oldGroup))
  void refresh()
})

const hardware = computed(() => !!props.snap.hardware || [clockID, powerID, tempID].some(id => sample.value.readings?.[id]))
const usage = computed(() => {
  const { readings, update_every } = sample.value
  const cpu = readings?.['system.cpu']
  const ram = readings?.['system.ram']
  const idle = isFresh(cpu, now.value, update_every) ? cpu?.values?.idle : undefined
  const used = isFresh(ram, now.value, update_every) ? ram?.values?.used : undefined
  const total = props.snap.memory_total
  const fallbackCPU = props.snap.cpu_unavailable ? undefined : props.snap.cpu_percent
  const percent = !cpu ? fallbackCPU : idle == null ? undefined : 100 - idle
  const memory = !ram ? props.snap.memory_used : used == null ? undefined : used * 2 ** 20
  return [
    { label: 'CPU 使用率', value: percent, source: cpu },
    { label: '内存使用率', value: memory != null && total > 0 ? memory / total * 100 : undefined, source: ram,
      detail: memory != null && total > 0 && memory >= 0 && memory <= total ? bytes(memory) + ' / ' + bytes(total) : '' },
  ]
})
function valid(n?: number): n is number {
  return n != null && n >= 0 && n <= 100
}
</script>

<template>
  <div class="resources">
    <div v-if="supported" class="updates">
      <span v-if="busy">正在刷新本机快照…</span>
      <span v-else-if="paused">已暂停自动更新</span>
      <span v-else-if="interrupted" class="warning">更新中断，将自动重试</span>
      <span v-else class="active">每 {{ seconds }} 秒读取一次</span>
      <button type="button" :disabled="busy" @click="paused = !paused">{{ paused ? '继续更新' : '暂停更新' }}</button>
    </div>
    <p v-else-if="snap.captured_at" class="empty">当前没有自动更新的读数，点击刷新可重读。</p>
    <div class="usage">
      <div v-for="item of usage" :key="item.label">
        <div class="line">
          <b>{{ item.label }}</b>
          <strong v-if="valid(item.value)">{{ item.value.toFixed(1) }}%</strong>
          <span v-else>{{ item.source && !isFresh(item.source, now, sample.update_every) ? '数据过期' : '暂无读数' }}</span>
        </div>
        <meter v-if="valid(item.value)" min="0" max="100" :value="item.value" :aria-label="item.label" />
        <div class="line">
          <span v-if="!item.source">手动快照</span>
          <span v-else-if="valid(item.value)">采样 {{ new Date(item.source.at * 1000).toLocaleTimeString('zh-CN', { hour12: false }) }}</span>
          <span v-if="item.detail">{{ item.detail }}</span>
        </div>
      </div>
    </div>
    <HardwarePanel v-if="hardware" :hardware="snap.hardware" :os="snap.os" :arch="snap.arch"
      :readings="sample.readings" :interval="sample.update_every" :now="now" :live="enabled && !interrupted" />
    <p class="empty">设备累计量与进程快照<template v-if="snap.captured_at"> · {{ new Date(snap.captured_at * 1000).toLocaleTimeString('zh-CN', { hour12: false }) }}</template></p>
    <ResourceIO v-model:open="diskOpen" kind="disk" :items="snap.disks" :sample="sample" :now="now" />
    <ResourceIO v-model:open="netOpen" kind="net" :items="snap.networks" :sample="sample" :now="now" />
  </div>
</template>

<style scoped>
.updates,.line { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:4px 10px; }
.updates,.line span { font-size:13px; color:#94a3b8; }
.updates { margin-bottom:10px; }
.active::before { content:''; display:inline-block; width:7px; height:7px; border-radius:50%; background:#2dd4bf; margin-right:8px; }
button { font:inherit; border:1px solid #475569; background:#111e30; border-radius:7px; color:#e2e8f0; padding:7px 12px; cursor:pointer; }
button:hover:not(:disabled) { border-color:#2dd4bf; }
.usage { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,265px),1fr)); gap:10px; margin-bottom:12px; font-variant-numeric:tabular-nums; }
.usage > div { background:#0f172a; border:1px solid #334155; border-radius:10px; padding:12px 14px; }
.usage strong { color:#f1f5f9; font-size:20px; }
meter { display:block; width:100%; height:14px; margin:6px 0; background:none; border:0; }
meter::-webkit-meter-bar { background:#334155; border:0; }
meter::-webkit-meter-optimum-value { background:#2dd4bf; }
meter::-moz-meter-bar { background:#2dd4bf; }
</style>
