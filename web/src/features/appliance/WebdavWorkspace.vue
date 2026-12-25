<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type WebdavSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<WebdavSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.webdav() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取 WebDAV' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="WebDAV">
    <header><h2><AppIcon name="webdav" :size="22" />WebDAV</h2><p>查看本机 WebDAV 是否监听，以及共享目录。不显示凭据，也不改配置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <ul v-if="snap">
      <li><b>HTTP</b><span>{{ snap.listening_http ? snap.http_port + ' 端口正在监听' : snap.http_port + ' 端口未监听' }}</span></li>
      <li><b>HTTPS</b><span>{{ snap.listening_https ? snap.https_port + ' 端口正在监听' : snap.https_port + ' 端口未监听' }}</span></li>
    </ul>
    <p v-if="snap?.engine">引擎 {{ snap.engine }}</p>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <ul v-if="snap?.roots.length">
      <li v-for="item in snap.roots" :key="item"><b>目录</b><span>{{ item }}</span></li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
