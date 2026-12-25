<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type PrinterSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<PrinterSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.printers() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取打印机' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="打印机">
    <header><h2><AppIcon name="printers" :size="22" />打印机</h2><p>查看本机 CUPS 是否监听，并列出打印机。不显示设备凭据，也不改配置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap">{{ snap.listening ? '631 端口正在监听' : '631 端口未监听' }}</p>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else-if="snap">
      <li v-for="item in snap.printers" :key="item.name">
        <b>{{ item.name }}{{ item.default ? ' · 默认' : '' }}</b>
        <span>{{ item.info || item.uri || '未配置设备' }}</span>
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
