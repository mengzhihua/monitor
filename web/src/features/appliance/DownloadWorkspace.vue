<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { applianceApi, type DownloadJob } from '../../api/appliance/client'
import type { DesktopFiles } from '../workspace/contracts'
import { pageVisible } from '../../visibility'
import { bytes } from '../../size'
import AppIcon from '../../components/AppIcon.vue'

const props = defineProps<{ desktopFiles?: DesktopFiles; visible?: boolean }>()
defineEmits<{ close: [] }>()
const jobs = ref<DownloadJob[]>([])
const url = ref('')
const path = ref('')
const folder = computed(() => props.desktopFiles?.folder?.path)
const active = computed(() => pageVisible.value && (!props.desktopFiles || props.visible))
const error = ref('')
const loadError = ref('')
const busy = ref(false)
const controller = new AbortController()
const states: Record<string, string> = { running: '下载中', done: '已完成', canceled: '已取消', failed: '失败' }
let timer = 0
let current: AbortController | undefined
function pause() {
  window.clearTimeout(timer)
  current?.abort()
}
async function refresh() {
  pause()
  if (!active.value || controller.signal.aborted) return
  const request = current = new AbortController()
  try {
    const data = await applianceApi.downloads(request.signal)
    if (request.signal.aborted) return
    jobs.value = data.jobs
    loadError.value = ''
  } catch (reason) {
    if (!request.signal.aborted) loadError.value = reason instanceof Error ? reason.message : '无法读取下载任务'
  } finally {
    if (!request.signal.aborted && !loadError.value && (!props.desktopFiles || jobs.value.some(job => job.state === 'running'))) {
      timer = window.setTimeout(refresh, 2000)
    }
  }
}
function destination() {
  if (!folder.value || folder.value === '.') return path.value
  let name = path.value
  if (!name) {
    try { name = decodeURIComponent(new URL(url.value).pathname.split('/').pop() || '') }
    catch { throw new Error('请检查下载地址并填写文件名') }
  }
  if (!name || name.includes('/') || name.includes('\\') || name === '.' || name === '..') {
    throw new Error('请填写当前目录内的文件名')
  }
  return folder.value + '/' + name
}
async function submit(cancelID?: string) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    if (cancelID) await applianceApi.cancelDownload(cancelID, controller.signal)
    else {
      await applianceApi.startDownload(url.value, destination(), controller.signal)
      url.value = ''
      path.value = ''
    }
    await refresh()
  } catch (reason) { error.value = reason instanceof Error ? reason.message : '下载操作失败' }
  finally { busy.value = false }
}
watch(active, visible => { if (visible) void refresh(); else pause() }, { immediate: true })
watch(folder, () => { path.value = '' })
onBeforeUnmount(() => { pause(); controller.abort() })
defineExpose({ canLeave: () => !busy.value })
</script>

<template>
  <section class="appliance" aria-label="下载中心">
    <header><h2><AppIcon name="download" :size="22" />下载中心</h2><p>把 HTTP 或 HTTPS 地址下载到本机文件根目录，单文件上限 128 MiB。</p></header>
    <p v-if="desktopFiles">保存目录 · /{{ folder === '.' ? '' : folder }}</p>
    <form class="row" @submit.prevent="submit()">
      <input v-model="url" :disabled="busy" required placeholder="https://example.com/file.bin" aria-label="下载地址" />
      <input v-model="path" :disabled="busy" :placeholder="folder && folder !== '.' ? '文件名，默认取自网址' : '保存路径，默认用网址文件名'" aria-label="保存路径" />
      <button class="primary" :disabled="busy">开始下载</button>
      <button type="button" :disabled="busy" @click="refresh">刷新</button>
    </form>
    <p v-if="error || loadError" class="error" role="alert">{{ error || loadError }}</p>
    <p v-if="!jobs.length && !loadError" class="empty">当前没有下载任务。</p>
    <ul v-else>
      <li v-for="item in jobs" :key="item.id">
        <div>
          <b>{{ item.path }}</b>
          <span>{{ states[item.state] || item.state }} · {{ bytes(item.written) }}<template v-if="item.state === 'running' && item.size"> / {{ bytes(item.size) }}</template> · {{ item.url }}</span>
          <progress v-if="item.state === 'running'" :aria-label="item.path + ' 下载进度'" :max="item.size || 1" :value="item.size ? item.written : undefined" />
          <span v-if="item.error" class="error">{{ item.error }}</span>
        </div>
        <button v-if="item.state === 'running'" :disabled="busy" @click="submit(item.id)">取消</button>
        <button v-else-if="desktopFiles && item.state === 'done'" :disabled="!desktopFiles.available" @click="desktopFiles.open(item.path, true)">定位文件</button>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; display:block; }
.row, li { display:flex; gap:10px; align-items:center; flex-wrap:wrap; }
input { flex:1 1 200px; min-width:0; border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; } button:disabled { opacity:.45; }
ul { list-style:none; padding:0; display:grid; gap:10px; margin-top:12px; } li > div { flex:1 1 220px; min-width:0; overflow-wrap:anywhere; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; justify-content:space-between; }
progress { width:100%; height:7px; accent-color:#2dd4bf; }
.error { color:#fca5a5; }
@media (max-width:720px) {
  .row input { flex-basis:100%; min-height:44px; font-size:16px; }
  button { min-height:42px; }
}
</style>
