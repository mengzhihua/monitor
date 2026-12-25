<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type ResourceSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<ResourceSnapshot | null>(null)
const error = ref('')
function bytes(n: number) {
  if (n < 1024) return n + ' B'
  const units = ['KiB', 'MiB', 'GiB', 'TiB']
  let value = n / 1024
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) { value /= 1024; unit++ }
  return value.toFixed(value >= 10 ? 0 : 1) + ' ' + units[unit]
}
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.resources() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取资源监视器' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="资源监视器">
    <header><h2><AppIcon name="resources" :size="22" />资源监视器</h2><p>查看本机 CPU、内存、磁盘、网络和占用最高的进程。不结束进程。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <ul v-if="snap">
      <li><b>CPU</b><span>{{ snap.cpu_percent.toFixed(1) }}%</span></li>
      <li><b>内存</b><span>{{ bytes(snap.memory_used) }} / {{ bytes(snap.memory_total) }} · {{ snap.memory_percent.toFixed(1) }}%</span></li>
    </ul>
    <h3 v-if="snap?.disks.length">磁盘</h3>
    <ul v-if="snap?.disks.length">
      <li v-for="item in snap.disks" :key="item.name">
        <b>{{ item.name }}</b>
        <span>读取 {{ bytes(item.read) }} · 写入 {{ bytes(item.write) }}</span>
      </li>
    </ul>
    <h3 v-if="snap?.networks.length">网络</h3>
    <ul v-if="snap?.networks.length">
      <li v-for="item in snap.networks" :key="item.name">
        <b>{{ item.name }}</b>
        <span>接收 {{ bytes(item.recv) }} · 发送 {{ bytes(item.sent) }}</span>
      </li>
    </ul>
    <h3 v-if="snap">进程</h3>
    <ul v-if="snap">
      <li v-for="item in snap.processes" :key="item.pid">
        <b>{{ item.name || '未知进程' }} · {{ item.pid }}</b>
        <span>CPU {{ item.cpu.toFixed(1) }}% · 内存 {{ bytes(item.memory) }}</span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
h3 { margin:16px 0 0; font-size:15px; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
