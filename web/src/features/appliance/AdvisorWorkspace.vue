<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type AdvisorSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<AdvisorSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.advisor() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取安全检查' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="安全顾问">
    <header><h2><AppIcon name="shield" :size="22" />安全顾问</h2><p>只读查看本机监听端口、SSH 和防火墙状态。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <ul v-if="snap">
      <li v-for="item in snap.checks" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.status }}<template v-if="item.detail"> · {{ item.detail }}</template></span>
      </li>
    </ul>
    <h3>监听端口</h3>
    <p v-if="snap && !snap.listeners.length" class="empty">没有读到监听端口。</p>
    <ul v-else-if="snap">
      <li v-for="item in snap.listeners" :key="item.address + ':' + item.port">
        <b>{{ item.port }}</b>
        <span>{{ item.address }}</span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span,h3 { color:#94a3b8; font-size:13px; display:block; }
h3 { margin:16px 0 8px; color:#e2e8f0; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
