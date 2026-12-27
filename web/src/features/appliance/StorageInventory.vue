<script setup lang="ts">
import { computed, ref } from 'vue'
import type { StorageArray, StorageSnapshot, StorageVolume } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'
import { bytes } from '../../size'

const props = defineProps<{ snap: StorageSnapshot; desktopEnabled: boolean }>()
defineEmits<{ analyze: []; plugins: [] }>()
const query = ref('')
const sort = ref('free')
const threshold = ref(10)
const onlyLow = ref(false)
const actions: Record<string, string> = { recovery: '重建', resync: '重新同步', reshape: '调整结构', check: '一致性检查', repair: '修复' }
const health: Record<string, string> = { passed: '通过', failed: '故障', standby: '待机，已跳过', unknown: '结果未知', unavailable: '无法读取' }

function freePercent(v: StorageVolume) {
  return v.total > 0 && v.free >= 0 && v.free <= v.total ? v.free / v.total * 100 : undefined
}
function low(v: StorageVolume) {
  return !v.read_only && (freePercent(v) ?? Infinity) <= threshold.value
}
function degraded(a: StorageArray) {
  return !!a.failed?.length || (a.expected != null && a.active != null && a.active < a.expected)
}
function arrayState(a: StorageArray) {
  if (a.state === 'inactive') return '未启用'
  if (degraded(a)) return '降级'
  if (a.state !== 'active') return a.state || '状态未知'
  return a.expected && a.active === a.expected ? '成员齐全' : '活动中'
}
const lowCount = computed(() => props.snap.volumes.filter(low).length)
const unreadable = computed(() => props.snap.volumes.filter(v => freePercent(v) == null).length)
const failed = computed(() => props.snap.disks.filter(d => d.smart === 'failed').length)
const measured = computed(() => props.snap.disks.filter(d => ['failed', 'passed'].includes(d.smart || '')).length)
const affected = computed(() => props.snap.arrays.filter(a => degraded(a) || a.state === 'inactive').length)
const volumes = computed(() => {
  const term = query.value.trim().toLowerCase()
  return props.snap.volumes.filter(v => (!onlyLow.value || low(v)) &&
    [v.mount, v.device, v.fstype].some(value => value.toLowerCase().includes(term))).sort((a, b) => {
      if (sort.value === 'capacity') return b.total - a.total
      if (sort.value === 'mount') return a.mount.localeCompare(b.mount)
      return Number(!!a.read_only) - Number(!!b.read_only) || (freePercent(a) ?? 101) - (freePercent(b) ?? 101)
    })
})
</script>

<template>
  <div class="storage-summary">
    <div :class="{ warn: lowCount }"><span>挂载卷</span><strong>{{ snap.volumes.length }}</strong>
      <small>空间紧张 {{ lowCount }} · 容量未知 {{ unreadable }}</small></div>
    <div :class="{ bad: failed }"><span>SMART 检测覆盖</span><strong>{{ measured }} / {{ snap.disks.length }}</strong>
      <small>{{ failed ? '故障 ' + failed : '已通过 ' + measured }} · 未知 {{ snap.disks.length - measured }}</small></div>
    <div :class="{ bad: affected }"><span>软件 RAID</span><strong>{{ snap.arrays.length }}</strong>
      <small>降级或未启用 {{ affected }}</small></div>
  </div>
  <section class="volumes">
    <div class="section-heading">
      <h3>存储卷</h3>
      <button v-if="desktopEnabled" @click="$emit('analyze')"><AppIcon name="analysis" :size="16" />打开空间分析</button>
      <button v-else @click="$emit('plugins')">前往插件管理</button>
    </div>
    <p>{{ desktopEnabled ? '空间分析只读取云桌面授权的文件目录。' : '启用云桌面后，可分析授权目录中的大文件和文件类型。' }}共享存储空间的挂载卷按挂载点分别显示。</p>
    <div class="filters" v-if="snap.volumes.length">
      <input type="search" v-model="query" aria-label="搜索存储卷" placeholder="搜索挂载点、设备或文件系统">
      <select v-model="sort" aria-label="存储卷排序">
        <option value="free">可用比例从低到高</option><option value="capacity">容量从大到小</option><option value="mount">按挂载点</option>
      </select>
      <label>空间紧张
        <select v-model="threshold" aria-label="可用空间提示阈值">
          <option v-for="n in [5, 10, 15, 20]" :key="n" :value="n">可用 ≤ {{ n }}%</option>
        </select>
      </label>
      <button :aria-pressed="onlyLow" @click="onlyLow = !onlyLow">只看紧张卷 ({{ lowCount }})</button>
    </div>
    <p v-if="!snap.volumes.length" class="empty">未读取到挂载卷。</p>
    <p v-else-if="!volumes.length" class="empty" role="status">没有符合条件的存储卷。<button @click="query = ''; onlyLow = false">清除筛选</button></p>
    <ul v-else aria-label="挂载卷列表" class="cards">
      <li v-for="v in volumes" :key="v.mount" :class="{ warn: low(v) }">
        <div class="line"><b>{{ v.mount }}</b><em v-if="v.read_only">只读</em><em v-else-if="low(v)">空间紧张</em></div>
        <span>{{ v.device }} · {{ v.fstype }}</span>
        <template v-if="freePercent(v) != null">
          <progress :aria-label="v.mount + ' 已用及保留空间'" :max="v.total" :value="v.total - v.free" />
          <div class="line capacity"><b>可用 {{ bytes(v.free) }} / {{ bytes(v.total) }}</b>
            <strong>{{ freePercent(v)?.toFixed(1) }}%</strong></div>
        </template>
        <p v-else>容量未知</p>
      </li>
    </ul>
  </section>
  <h3>软件 RAID</h3>
  <p v-if="!snap.arrays.length" class="empty">未读取到 Linux 软件 RAID 阵列。</p>
  <ul v-else aria-label="阵列列表" class="cards">
    <li v-for="a in snap.arrays" :key="a.name" :class="{ bad: degraded(a) || a.state === 'inactive' }">
      <div class="line"><b>{{ a.name }} · {{ a.level?.toUpperCase() || '级别未知' }}</b><em>{{ arrayState(a) }}{{ a.read_only ? ' · 只读' : '' }}</em></div>
      <span>成员{{ a.expected && a.active != null ? ' ' + a.active + '/' + a.expected : '' }} · {{ a.devices?.join('、') || '未上报' }}</span>
      <span v-if="a.failed?.length" class="failure">故障盘 {{ a.failed.join('、') }}</span>
      <span v-if="a.spares?.length">热备盘 {{ a.spares.join('、') }}</span>
      <div v-if="a.operation" class="operation">
        {{ actions[a.operation] || a.operation }} · {{ a.progress == null ? '等待进度' : a.progress + '%' }}
        <progress v-if="a.progress != null" :aria-label="a.name + ' 操作进度'" max="100" :value="a.progress" />
      </div>
    </li>
  </ul>
  <h3>磁盘</h3>
  <p v-if="!snap.disks.length" class="empty">当前系统未提供块设备清单。</p>
  <template v-else>
    <p v-if="snap.smart_reason" class="warning" role="status">{{ snap.smart_reason }}</p>
    <p v-else>显示系统提供的健康状态。smartctl 每次最多检查 8 个设备，支持待机检测时跳过休眠盘。缺失数据记为未知。</p>
    <ul class="cards" aria-label="磁盘列表">
      <li v-for="d in snap.disks" :key="d.name" :class="{ bad: d.smart === 'failed' }">
        <div class="line"><b>{{ d.name }} · {{ bytes(d.size || undefined) }}</b><em :class="{ pass: d.smart === 'passed' }">SMART {{ health[d.smart || ''] || '未检测' }}</em></div>
        <span>{{ [d.model || '未知型号', d.bus, d.rotational == null ? '' : d.rotational ? '旋转介质' : '非旋转介质'].filter(Boolean).join(' · ') }}</span>
        <div class="readings">
          <span v-if="d.temperature != null">温度 {{ d.temperature }} °C</span>
          <span v-if="d.power_on_hours != null">通电 {{ d.power_on_hours.toLocaleString() }} 小时</span>
          <span v-if="d.power_cycles != null">上电 {{ d.power_cycles.toLocaleString() }} 次</span>
          <span v-if="d.percentage_used != null">预计寿命已用 {{ d.percentage_used }}%</span>
        </div>
      </li>
    </ul>
  </template>
</template>

<style scoped>
.storage-summary, .cards { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,235px),1fr)); gap:10px; }
.storage-summary { grid-template-columns:repeat(auto-fit,minmax(min(100%,160px),1fr)); }
.storage-summary > div { background:#102237; border:1px solid #2a445d; border-radius:10px; display:grid; padding:14px; gap:6px; }
.storage-summary strong { font:600 24px/1.1 system-ui; color:#e2e8f0; }
p, small, .storage-summary span { margin:5px 0; font-size:13px; color:#9eb1c8; line-height:1.5; }
.storage-summary span, .storage-summary small { margin:0; }
.section-heading, .line, .filters, .filters label, button, .readings { display:flex; align-items:center; flex-wrap:wrap; gap:6px 10px; }
.section-heading, .line { justify-content:space-between; }
.section-heading { margin:18px 0 8px; }
.section-heading h3 { margin:0; }
.filters { margin:12px 0; font-size:13px; }
input, select, button { border-radius:7px; background:#101d2f; border:1px solid #41536d; font:inherit; color:#dae7f6; padding:8px 10px; min-width:0; min-height:36px; max-width:100%; }
input { flex:1 1 225px; }
button, select { cursor:pointer; }
button:hover, button[aria-pressed=true], .section-heading button { background:#103b40; border-color:#29817e; color:#83efdb; }
em { font:500 12px/1.4 system-ui; color:#bfd1eb; background:#203149; padding:3px 8px; border-radius:5px; }
progress { appearance:none; display:block; margin:12px 0 8px; width:100%; height:8px; border:none; overflow:hidden; border-radius:5px; background:#2c4056; }
progress::-webkit-progress-bar { background:#2c4056; }
progress::-webkit-progress-value { background:var(--bar,#38bdf8); border-radius:5px; }
progress::-moz-progress-bar { background:var(--bar,#38bdf8); border-radius:5px; }
.capacity { font-size:13px; font-variant-numeric:tabular-nums; }
.capacity b { font-weight:400; }
.capacity strong, .pass { color:#5eead4; }
.readings { margin-top:6px; }
.cards .readings span { color:#dbeafe; }
.cards .warn, .storage-summary .warn { border-color:#926532; }
.cards .bad, .storage-summary .bad { border-color:#97464d; }
.warn progress { --bar:#fbbf24; }
.warn strong, .warn em, .warn small { color:#fcd34d; }
.bad em, .bad small, .cards .failure { color:#fda4af; }
.operation { margin-top:10px; color:#93c5fd; }
@media (max-width:720px) {
  .storage-summary { grid-template-columns:1fr; gap:6px; }
  .storage-summary > div { grid-template-columns:minmax(0,1fr) auto; align-items:center; padding:9px 12px; gap:2px 8px; }
  .storage-summary strong { grid-area:1/2/3; font-size:21px; }
  input, select { font-size:16px; }
  input, select, button { min-height:44px; }
}
</style>
