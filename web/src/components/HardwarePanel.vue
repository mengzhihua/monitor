<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Hardware, HardwareReadings } from '../api/monitoring/hardware'
import { clockID, clockLabel, coresID, hardwareTitles, isFresh, memoryDetails, memorySize, powerID, powerLines, tempID, topology } from '../hardware'
import AppIcon from './AppIcon.vue'

const props = defineProps<{
  hardware?: Hardware
  readings?: HardwareReadings
  status?: string
  now: number
  interval?: number
  os?: string
  arch?: string
  compact?: boolean
  light?: boolean
  charts?: string[]
  live?: boolean
}>()
const emit = defineEmits<{ chart: [id: string] }>()
const expanded = ref(false)
const offline = computed(() => props.status === 'offline')
const unavailable = computed(() => offline.value || props.status === 'stale')
const clock = computed(() => values(clockID))
const powers = computed(() => powerLines(values(powerID)))
const temperature = computed(() => values(tempID)?.cpu)
const memory = computed(() => memoryDetails(props.hardware))
const configured = computed(() => props.hardware?.modules?.some(m => m.configured_mt))
const fixedClocks = computed(() => [
  props.hardware?.base_mhz && '基础 ' + clockLabel(props.hardware.base_mhz),
  props.hardware?.max_mhz && '最高 ' + clockLabel(props.hardware.max_mhz),
].filter(Boolean).join(' · '))
const range = computed(() => {
  const { min, max } = clock.value ?? {}
  return min && max && min < max ? clockLabel(min) + ' – ' + clockLabel(max) : ''
})
const ids = [clockID, powerID, tempID]
const sampleStatus = computed(() => {
  if (offline.value) return '已离线'
  if (props.status === 'stale') return '数据过期'
  if (!ids.some(id => props.readings?.[id]?.at)) return '暂无动态样本'
  const latest = Math.max(...ids.map(id => values(id) ? props.readings?.[id]?.at ?? 0 : 0))
  if (!latest) return '样本已过期'
  if (ids.some(id => props.readings?.[id]?.at && !values(id))) return '部分过期 · ' + time(latest)
  return (props.live ? '实时 ' : '采样 ') + time(latest)
})

function time(at?: number) {
  return at ? new Date(at * 1000).toLocaleTimeString('zh-CN', { hour12: false }) : ''
}
function values(id: string) {
  const r = props.readings?.[id]
  return !unavailable.value && isFresh(r, props.now, props.interval) ? r?.values : undefined
}
function missing(id: string) {
  return offline.value ? '已离线' : unavailable.value || props.readings?.[id] ? '数据过期' : '未上报'
}
function canOpen(id: string) {
  return props.charts?.includes(id)
}
</script>

<template>
  <section v-if="hardware || readings" class="hw" :class="{ compact, light, expanded }" aria-label="主机硬件">
    <div class="hw-top">
      <div><strong>{{ compact ? '硬件' : '硬件概览' }}</strong><span class="hw-time">{{ sampleStatus }}</span></div>
      <button type="button" class="hw-toggle" :aria-expanded="expanded" @click="expanded = !expanded">
        {{ expanded ? '收起详情' : '硬件详情' }} <span aria-hidden="true">{{ expanded ? '−' : '+' }}</span>
      </button>
    </div>
    <div class="hw-grid">
      <div class="hw-cpu">
        <span class="hw-label"><AppIcon name="cpu" :size="15" />处理器</span>
        <strong class="hw-model">{{ hardware?.cpu_model || '未上报型号' }}</strong>
        <span class="hw-sub">{{ topology(hardware) || hardware?.machine }}<template v-if="fixedClocks && !compact">{{ topology(hardware) || hardware?.machine ? ' · ' : '' }}{{ fixedClocks }}</template></span>
      </div>
      <div>
        <span class="hw-label"><AppIcon name="clock" :size="15" />动态主频</span>
        <strong :class="{ absent: !clock?.average }">{{ clockLabel(clock?.average) || missing(clockID) }}</strong>
        <span v-if="range" class="hw-sub">{{ range }}</span>
      </div>
      <div class="hw-ram">
        <span class="hw-label"><AppIcon name="memory" :size="15" />物理内存</span>
        <strong :class="{ absent: !hardware?.memory_bytes }">{{ memorySize(hardware?.memory_bytes) || '未上报' }}</strong>
        <span class="hw-sub">{{ memory || '配置速率未上报' }}</span>
      </div>
      <div class="hw-power">
        <span class="hw-label"><AppIcon name="power" :size="15" />{{ powers[0]?.name }}功率</span>
        <strong :class="{ absent: !powers.length }">{{ powers[0]?.text || missing(powerID) }}</strong>
        <span v-if="powers.length > 1" class="hw-sub">{{ powers[1]?.name }} {{ powers[1]?.text }}</span>
      </div>
      <div>
        <span class="hw-label"><AppIcon name="thermometer" :size="15" />CPU 温度</span>
        <strong :class="{ absent: !temperature }">{{ temperature ? Number(temperature.toFixed(1)) + ' °C' : missing(tempID) }}</strong>
      </div>
    </div>
    <div v-if="expanded" class="hw-details">
      <div class="hw-specs">
        <div v-if="hardware?.machine"><span>设备型号</span><b>{{ hardware.machine }}</b></div>
        <div v-if="fixedClocks"><span>处理器规格</span><b>{{ fixedClocks }}</b></div>
        <div v-if="clock?.average"><span>本次主频</span><b>{{ Number(clock.average.toFixed(1)) }} MHz</b></div>
        <div v-for="item in powers" :key="item.id"><span>{{ item.name }}功率</span><b>{{ item.text }}</b></div>
      </div>
      <p v-if="powers.length > 1">各项功率的测量范围可能重叠，不能直接相加。</p>
      <p v-if="!unavailable && !readings?.[powerID]">尚无功率样本。请确认主机提供功耗传感器，且采集进程有读取权限。</p>
      <div class="hw-section">内存配置 <span>{{ hardware?.memory_source }}</span></div>
      <div v-for="(m, i) in hardware?.modules" :key="i" class="hw-module">
        <b>{{ m.slot || '插槽 ' + (i + 1) }}</b>
        <span>{{ [m.type, memorySize(m.bytes)].filter(Boolean).join(' · ') }}</span>
        <span>配置 {{ m.configured_mt ? m.configured_mt + ' MT/s' : '未上报' }}</span>
        <span>额定 {{ m.rated_mt ? m.rated_mt + ' MT/s' : '未上报' }}</span>
        <span v-if="m.reported_mhz">系统报告 {{ m.reported_mhz }} MHz</span>
      </div>
      <p v-if="!configured">未读取到配置速率。固件、虚拟机或采集权限可能限制内存信息。</p>
      <div class="hw-section">传感器来源</div>
      <div v-for="id in ids" :key="id" class="hw-source">
        <span>{{ hardwareTitles[id] }}</span>
        <b>{{ readings?.[id]?.source || (readings?.[id] ? '来源未提供' : missing(id)) }}</b>
        <span v-if="readings?.[id]">{{ values(id) ? time(readings?.[id]?.at) : missing(id) }}</span>
      </div>
      <p v-if="!offline && readings?.[clockID]?.source === 'scaling_cur_freq'">频率由调频驱动上报，可能为请求频率。</p>
      <p v-if="!offline && !readings?.[clockID]">
        <template v-if="os === 'darwin' && arch === 'arm64'">Apple 芯片需已有权限运行 powermetrics 才能读取动态主频。</template>
        <template v-else-if="os === 'darwin' && arch === 'amd64'">Intel Mac 需可用的 Intel Power Gadget 才能读取动态主频。</template>
        <template v-else>请确认该主机已启用 CPU 采集，且系统提供可读的频率传感器。</template>
      </p>
    </div>
    <div v-if="charts?.length && (!compact || expanded)" class="hw-actions">
      <span>查看趋势</span>
      <template v-for="id in [clockID, coresID, powerID, tempID]" :key="id">
        <button v-if="canOpen(id)" type="button" @click="emit('chart', id)">{{ hardwareTitles[id] }} <span aria-hidden="true">↗</span></button>
      </template>
    </div>
  </section>
</template>

<style scoped>
.hw {
  --ink:#e8f2ff; --soft:#a4b8d1; --line:#293d53; --accent:#6ae3d0; --surface:#101e30; --tint:#142b3c;
  container-type:inline-size; min-width:0; padding:14px 16px; margin:0 0 18px; color:var(--ink); border:1px solid var(--line);
  background:var(--surface); border-radius:11px; font-size:12px; line-height:1.55; overflow-wrap:anywhere; font-variant-numeric:tabular-nums;
}
.hw.compact { margin:12px 0 0; padding:10px 12px; background:var(--surface); }
.hw.light { --ink:#162e49; --soft:#506680; --line:#d6e3f0; --accent:#096e78; --surface:#f6fafe; --tint:#e3f0fc; }
.hw .hw-top, .hw .hw-top>div, .hw .hw-actions, .hw .hw-label, .hw .hw-section { display:flex; align-items:center; gap:8px; }
.hw .hw-top, .hw .hw-top>div, .hw .hw-actions { flex-wrap:wrap; }
.hw .hw-top { justify-content:space-between; margin-bottom:10px; }
.hw .hw-top strong { color:var(--ink); font-size:14px; }
.hw .hw-label, .hw .hw-sub, .hw .hw-time, .hw .hw-section span, .hw .hw-specs span, .hw .hw-details p, .hw .hw-actions { color:var(--soft); font-size:12px; }
.hw button.hw-toggle, .hw .hw-actions button { display:inline-flex; align-items:center; gap:6px; padding:5px 9px; border-radius:6px; color:var(--accent); background:var(--tint); border:1px solid transparent; cursor:pointer; font:inherit; white-space:normal; }
.hw button.hw-toggle:hover, .hw .hw-actions button:hover { border-color:var(--accent); background:var(--tint); }
.hw button:focus-visible { outline:2px solid var(--accent); outline-offset:2px; }
.hw .hw-grid { display:grid; grid-template-columns:1.65fr 1fr 1.18fr 1fr .84fr; gap:12px; }
.hw .hw-grid>div { min-width:0; display:flex; flex-direction:column; align-items:flex-start; gap:4px; }
.hw .hw-grid strong { font-size:21px; line-height:1.4; font-weight:600; letter-spacing:-.3px; color:var(--ink); }
.hw .hw-grid .hw-model { font-size:15px; letter-spacing:0; }
.hw .hw-grid .absent { font-size:15px; font-weight:400; color:var(--soft); }
.hw .hw-label { gap:5px; }
.hw .hw-label svg { color:var(--accent); flex:none; }
.hw .hw-details, .hw .hw-actions { margin-top:14px; padding-top:12px; border-top:1px solid var(--line); }
.hw .hw-specs, .hw .hw-module { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(164px,100%),1fr)); gap:8px; }
.hw .hw-specs>div { display:grid; gap:3px; }
.hw .hw-details b { font-weight:550; }
.hw .hw-section { font-weight:600; margin:14px 0 6px; font-size:13px; }
.hw .hw-section span { font-weight:400; }
.hw .hw-details p { margin:6px 0 0; }
.hw .hw-module, .hw .hw-source { padding:7px 0; border-top:1px solid var(--line); }
.hw .hw-source { display:flex; flex-wrap:wrap; gap:4px 12px; color:var(--soft); }
.hw .hw-source b { flex:1 1 100px; color:var(--ink); }
.hw.compact .hw-grid strong { font-size:15px; }
.hw.compact .hw-grid .hw-model, .hw.compact .hw-grid .absent { font-size:13px; }
@container (max-width:820px) {
  .hw .hw-grid { grid-template-columns:repeat(4,minmax(0,1fr)); }
  .hw .hw-cpu { grid-column:1/-1; }
}
@container (max-width:590px) {
  .hw .hw-grid { grid-template-columns:repeat(2,minmax(0,1fr)); }
  .hw .hw-module { grid-template-columns:repeat(2,minmax(0,1fr)); gap:3px 10px; }
  .hw .hw-grid strong { font-size:17px; }
  .hw .hw-grid .hw-model { font-size:14px; }
  .hw .hw-top>div { gap:2px 6px; }
}
@media (max-width:760px) {
  .hw:not(.expanded) { padding:9px 12px 12px; margin-bottom:12px; }
  .hw:not(.expanded) .hw-top { margin:0 0 5px; }
  .hw:not(.expanded) .hw-cpu .hw-label, .hw:not(.expanded) .hw-cpu .hw-sub, .hw:not(.expanded) .hw-actions { display:none; }
  .hw:not(.expanded) .hw-grid { gap:7px 12px; }
  .hw:not(.expanded) .hw-grid>div { gap:1px; }
  .hw:not(.expanded) .hw-grid .hw-model { font-size:13px; }
  .hw:not(.expanded) .hw-grid .hw-sub { font-size:11px; }
  .hw:not(.expanded) .hw-power .hw-sub { display:none; }
  .hw .hw-top { gap:3px; }
  .hw .hw-label { font-size:11px; }
}
@media (pointer:coarse) { .hw button.hw-toggle, .hw .hw-actions button { min-height:42px; } }
</style>
