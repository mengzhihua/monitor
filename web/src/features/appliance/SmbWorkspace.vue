<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type SmbSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<SmbSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.smb() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取 SMB' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="SMB">
    <header><h2><AppIcon name="smb" :size="22" />SMB</h2><p>查看本机 SMB 监听、协议和工作组。不显示密码，也不改配置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap">{{ snap.listening ? '445 端口正在监听' : '445 端口未监听' }}{{ snap.netbios ? ' · 139 端口正在监听' : '' }}</p>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else-if="snap">
      <li v-if="snap.workgroup"><b>工作组</b><span>{{ snap.workgroup }}</span></li>
      <li v-if="snap.server_name"><b>服务器名</b><span>{{ snap.server_name }}</span></li>
      <li v-if="snap.min_protocol || snap.max_protocol"><b>协议</b><span>{{ snap.min_protocol || '默认' }} – {{ snap.max_protocol || '默认' }}</span></li>
      <li v-if="snap.signing"><b>签名</b><span>{{ snap.signing }}</span></li>
      <li v-for="item in snap.shares" :key="item.name"><b>{{ item.name }}</b><span>{{ item.path || '未写 path' }}{{ item.guest ? ' · 允许访客' : '' }}</span></li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
