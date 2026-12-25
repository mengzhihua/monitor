<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type RadiusSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<RadiusSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.radius() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取 RADIUS' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="RADIUS">
    <header><h2><AppIcon name="radius" :size="22" />RADIUS</h2><p>查看本机 RADIUS 是否监听，并列出客户端。不显示共享密钥，也不改配置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <ul v-if="snap">
      <li><b>认证</b><span>{{ !snap.listen_available ? '无法检查 1812 端口监听状态' : (snap.listening_auth ? '1812 端口正在监听' : '1812 端口未监听') }}</span></li>
      <li><b>计费</b><span>{{ !snap.listen_available ? '无法检查 1813 端口监听状态' : (snap.listening_acct ? '1813 端口正在监听' : '1813 端口未监听') }}</span></li>
    </ul>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <ul v-if="snap?.clients.length">
      <li v-for="item in snap.clients" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.address || '未配置地址' }}</span>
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
