<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type DlnaSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<DlnaSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.dlna() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取媒体服务器' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="媒体服务器">
    <header><h2><AppIcon name="dlna" :size="22" />媒体服务器</h2><p>查看本机 DLNA 是否监听，并列出媒体目录。不改写配置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap">{{ snap.listening ? snap.port + ' 端口正在监听' : snap.port + ' 端口未监听' }}{{ snap.name ? ' · ' + snap.name : '' }}</p>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else-if="snap">
      <li v-for="item in snap.media_dirs" :key="item"><b>{{ item }}</b></li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
