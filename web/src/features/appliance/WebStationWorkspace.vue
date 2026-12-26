<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type WebStationSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<WebStationSnapshot | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.webStation() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取网站服务' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="网站服务">
    <header><h2><AppIcon name="webstation" :size="22" />网站服务</h2><p>查看本机网站监听、站点根目录和 PHP 套接字。不显示私钥，也不改配置。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap">{{ snap.listening_http ? '80 端口正在监听' : '80 端口未监听' }}{{ snap.listening_https ? ' · 443 端口正在监听' : '' }}</p>
    <p v-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else-if="snap">
      <li v-for="item in snap.sites" :key="item.engine + item.name + item.root"><b>{{ item.name || '未命名站点' }}</b><span>{{ item.engine }}{{ item.root ? ' · ' + item.root : '' }}{{ item.listen.length ? ' · ' + item.listen.join('、') : '' }}</span></li>
      <li v-for="item in snap.php_sockets" :key="item"><b>PHP</b><span>{{ item }}</span></li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; }
</style>
