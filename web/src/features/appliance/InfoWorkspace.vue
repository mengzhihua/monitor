<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type InfoCenter } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<InfoCenter | null>(null)
const error = ref('')
function bytes(n: number) {
  if (n < 1024) return n + ' B'
  const units = ['KiB', 'MiB', 'GiB', 'TiB']
  let value = n / 1024
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) { value /= 1024; unit++ }
  return value.toFixed(value >= 10 ? 0 : 1) + ' ' + units[unit]
}
function uptime(seconds: number) {
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  return (days ? days + ' 天 ' : '') + hours + ' 小时 ' + minutes + ' 分钟'
}
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.infoCenter() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取信息中心' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="信息中心">
    <header><h2><AppIcon name="info" :size="22" />信息中心</h2><p>查看本机主机名、系统、运行时间和时间同步状态。不修改系统设置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <ul v-if="snap">
      <li><b>主机名</b><span>{{ snap.hostname }}</span></li>
      <li><b>系统</b><span>{{ snap.platform || snap.os }} · {{ snap.arch }} · {{ snap.kernel || '未知内核' }}</span></li>
      <li><b>版本</b><span>{{ snap.version || '未知' }}</span></li>
      <li><b>运行时间</b><span>{{ uptime(snap.uptime) }}</span></li>
      <li><b>处理器</b><span>{{ snap.cpu_model || '未知型号' }} · {{ snap.cpu_cores }} 核 / {{ snap.logical_cpus || snap.cpu_cores }} 线程</span></li>
      <li><b>内存</b><span>{{ bytes(snap.memory_total) }}</span></li>
      <li><b>时间</b><span>{{ snap.timezone }} · NTP {{ snap.ntp.synchronized ? '已同步' : snap.ntp.enabled ? '已启用' : '未启用' }}</span></li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
