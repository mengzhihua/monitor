<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type DhcpSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<DhcpSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.dhcp() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取 DHCP' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="DHCP">
    <header><h2><AppIcon name="dhcp" :size="22" />DHCP</h2><p>读取本机 dhcpd 与 dnsmasq 的地址池和租约。不改配置，也不回收地址。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <h3 v-if="snap?.ranges.length">地址池</h3>
    <ul v-if="snap?.ranges.length">
      <li v-for="(item, index) in snap.ranges" :key="index">
        <b>{{ item.start }} – {{ item.end }}</b>
        <span>{{ item.subnet || item.source }}</span>
      </li>
    </ul>
    <h3 v-if="snap?.leases.length">租约</h3>
    <ul v-if="snap?.leases.length">
      <li v-for="item in snap.leases" :key="item.address + (item.mac || '')">
        <b>{{ item.address }}</b>
        <span>{{ item.hostname || '未知主机' }}<template v-if="item.mac"> · {{ item.mac }}</template></span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
h3 { margin:16px 0 0; font-size:15px; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
