<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type AntivirusSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<AntivirusSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.antivirus() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取杀毒服务' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="杀毒">
    <header><h2><AppIcon name="antivirus" :size="22" />杀毒</h2><p>查看本机 ClamAV 是否可用，以及病毒库时间。不显示扫描结果，也不改配置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap">{{ snap.listening ? '杀毒服务可用' : '杀毒服务未监听' }}</p>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else-if="snap">
      <li v-if="snap.socket"><b>套接字</b><span>{{ snap.socket }}</span></li>
      <li v-if="snap.port"><b>端口</b><span>{{ snap.port }}</span></li>
      <li v-if="snap.database_dir"><b>病毒库</b><span>{{ snap.database_dir }}</span></li>
      <li v-if="snap.signature_time"><b>更新时间</b><span>{{ new Date(snap.signature_time * 1000).toLocaleString() }}</span></li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
