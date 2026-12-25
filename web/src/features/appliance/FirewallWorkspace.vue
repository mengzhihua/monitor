<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type FirewallSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<FirewallSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.firewall() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取防火墙规则' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="防火墙">
    <header><h2><AppIcon name="firewall" :size="22" />防火墙</h2><p>列出本机 ufw、firewalld 或 iptables 规则。不添加、不删除规则。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap?.engine">引擎：{{ snap.engine }}</p>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else-if="snap">
      <li v-for="(item, index) in snap.rules" :key="index">
        <b>{{ item.source }}</b>
        <span>{{ item.text }}</span>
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
