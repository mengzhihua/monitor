<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type SnmpSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<SnmpSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.snmp() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取 SNMP' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="SNMP">
    <header><h2><AppIcon name="snmp" :size="22" />SNMP</h2><p>查看本机 SNMP 是否监听，以及位置和联系人。不显示团体名，也不改配置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <ul v-if="snap">
      <li><b>监听</b><span>{{ snap.listening ? '161 端口正在监听' : '161 端口未监听' }}</span></li>
      <li><b>位置</b><span>{{ snap.location || '未配置' }}</span></li>
      <li><b>联系人</b><span>{{ snap.contact || '未配置' }}</span></li>
    </ul>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
