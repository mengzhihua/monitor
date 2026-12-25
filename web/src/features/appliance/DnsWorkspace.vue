<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type DnsServerSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<DnsServerSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.dnsServer() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取 DNS 服务' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="DNS 服务">
    <header><h2><AppIcon name="dns" :size="22" />DNS 服务</h2><p>查看本机 DNS 服务是否监听，以及 BIND 区域。这与「网络」页里的客户端 DNS 不同。不改配置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <ul v-if="snap">
      <li><b>监听</b><span>{{ snap.listening ? '53 端口正在监听' : '53 端口未监听' }}</span></li>
      <li><b>引擎</b><span>{{ snap.engine || '未检测到' }}</span></li>
    </ul>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <ul v-if="snap?.zones.length">
      <li v-for="zone in snap.zones" :key="zone"><b>{{ zone }}</b></li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
