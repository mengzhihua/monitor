<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type SshSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<SshSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.ssh() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取 SSH' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="SSH">
    <header><h2><AppIcon name="ssh" :size="22" />SSH</h2><p>查看本机 SSH 与 SFTP 设置。不显示主机密钥，也不改配置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap">{{ snap.listening ? snap.port + ' 端口正在监听' : snap.port + ' 端口未监听' }}</p>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else-if="snap">
      <li><b>密码登录</b><span>{{ snap.password_auth ? '已启用' : '未启用' }}</span></li>
      <li><b>公钥登录</b><span>{{ snap.pubkey_auth ? '已启用' : '未启用' }}</span></li>
      <li><b>root 登录</b><span>{{ snap.permit_root_login || '未配置' }}</span></li>
      <li><b>SFTP</b><span>{{ snap.sftp ? '已启用' : '未启用' }}</span></li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
