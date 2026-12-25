<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type UsbDevice } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const devices = ref<UsbDevice[]>([])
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
  try { devices.value = (await applianceApi.usb()).devices }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取 USB 设备' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="USB 设备">
    <header><h2><AppIcon name="usb" :size="22" />USB 设备</h2><p>列出本机可移动磁盘及其挂载点。不执行弹出或格式化。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="!devices.length" class="empty">当前没有检测到 USB 或可移动磁盘。</p>
    <ul v-else>
      <li v-for="item in devices" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.model || '未知型号' }} · {{ bytes(item.size) }} · {{ item.mounts.join(', ') || '未挂载' }}</span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
