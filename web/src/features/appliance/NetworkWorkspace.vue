<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type NetworkSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<NetworkSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.network() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取网络信息' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="网络">
    <header><h2><AppIcon name="network" :size="22" />网络</h2><p>查看本机网卡、地址、默认网关和 DNS。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap">默认网关<br /><b>{{ snap.gateway || '未检测到' }}</b></p>
    <p v-if="snap">DNS<br /><b>{{ snap.dns.join(', ') || '未检测到' }}</b></p>
    <ul v-if="snap">
      <li v-for="item in snap.interfaces" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.addrs.join(', ') || '无地址' }}<template v-if="item.mac"> · {{ item.mac }}</template></span>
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
