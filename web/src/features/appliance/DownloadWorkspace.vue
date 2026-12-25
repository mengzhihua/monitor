<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { applianceApi, type DownloadJob } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const jobs = ref<DownloadJob[]>([])
const url = ref('')
const path = ref('')
const error = ref('')
const busy = ref(false)
let timer = 0

async function refresh() {
  try { jobs.value = (await applianceApi.downloads()).jobs }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取下载任务' }
}
async function start() {
  busy.value = true
  error.value = ''
  try {
    await applianceApi.startDownload(url.value, path.value)
    url.value = ''
    path.value = ''
    await refresh()
  } catch (reason) { error.value = reason instanceof Error ? reason.message : '无法开始下载' }
  finally { busy.value = false }
}
async function cancel(id: string) {
  busy.value = true
  try { await applianceApi.cancelDownload(id); await refresh() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法取消下载' }
  finally { busy.value = false }
}
onMounted(() => { void refresh(); timer = window.setInterval(() => { void refresh() }, 2000) })
onUnmounted(() => window.clearInterval(timer))
</script>

<template>
  <section class="appliance" aria-label="下载中心">
    <header><h2><AppIcon name="download" :size="22" />下载中心</h2><p>把 HTTP 或 HTTPS 地址下载到本机文件根目录，单文件上限 128 MiB。</p></header>
    <form class="row" @submit.prevent="start">
      <input v-model="url" required placeholder="https://example.com/file.bin" aria-label="下载地址" />
      <input v-model="path" placeholder="保存路径，默认用网址文件名" aria-label="保存路径" />
      <button class="primary" :disabled="busy">开始下载</button>
    </form>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="!jobs.length" class="empty">当前没有下载任务。</p>
    <ul v-else>
      <li v-for="item in jobs" :key="item.id">
        <div><b>{{ item.path }}</b><span>{{ item.state }} · {{ item.url }}<template v-if="item.error"> · {{ item.error }}</template></span></div>
        <button v-if="item.state === 'running'" :disabled="busy" @click="cancel(item.id)">取消</button>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
.row, li { display:flex; gap:10px; align-items:center; flex-wrap:wrap; }
input { flex:1; min-width:180px; border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; } button:disabled { opacity:.45; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; justify-content:space-between; }
.error { color:#fca5a5; }
</style>
