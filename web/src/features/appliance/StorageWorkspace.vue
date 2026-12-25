<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type StorageSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<StorageSnapshot | null>(null)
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
  try { snap.value = await applianceApi.storage() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取存储信息' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="存储管理">
    <header><h2><AppIcon name="storage" :size="22" />存储管理</h2><p>查看本机磁盘、挂载卷、软件 RAID 和 SMART 健康。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap && !snap.smart_available" class="warning" role="status">{{ snap.smart_reason }}</p>
    <h3>磁盘</h3>
    <p v-if="snap && !snap.disks.length" class="empty">当前系统没有列出块设备。</p>
    <ul v-else-if="snap">
      <li v-for="item in snap.disks" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.model || '未知型号' }} · {{ bytes(item.size) }}<template v-if="item.smart"> · SMART {{ item.smart }}</template><template v-if="item.temperature"> · {{ item.temperature }}°C</template></span>
      </li>
    </ul>
    <h3>存储卷</h3>
    <ul v-if="snap">
      <li v-for="item in snap.volumes" :key="item.mount">
        <b>{{ item.mount }}</b>
        <span>{{ item.device }} · {{ item.fstype }} · 可用 {{ bytes(item.free) }} / {{ bytes(item.total) }}</span>
      </li>
    </ul>
    <h3>软件 RAID</h3>
    <p v-if="snap && !snap.arrays.length" class="empty">没有检测到 mdadm 阵列。</p>
    <ul v-else-if="snap">
      <li v-for="item in snap.arrays" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.level }} · {{ item.state }} · {{ (item.devices || []).join(', ') }}</span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span,h3 { color:#94a3b8; font-size:13px; display:block; }
h3 { margin:16px 0 8px; color:#e2e8f0; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; } .warning { color:#fcd34d; }
</style>
