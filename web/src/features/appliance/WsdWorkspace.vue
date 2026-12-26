<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type WsdSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<WsdSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.wsd() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取 WS-Discovery' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="WS-Discovery">
    <header><h2><AppIcon name="wsd" :size="22" />WS-Discovery</h2><p>查看本机 WS-Discovery 是否监听，以及主机名和工作组。不改配置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap && !snap.listen_available" class="empty">{{ snap.reason }}</p>
    <p v-else-if="snap">{{ snap.listening ? '3702 端口正在监听' : '3702 端口未监听' }}{{ snap.engine ? ' · ' + snap.engine : '' }}</p>
    <p v-if="snap?.reason && snap.listen_available" class="empty">{{ snap.reason }}</p>
    <ul v-else-if="snap">
      <li v-if="snap.hostname"><b>主机名</b><span>{{ snap.hostname }}</span></li>
      <li v-if="snap.workgroup"><b>工作组</b><span>{{ snap.workgroup }}</span></li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
