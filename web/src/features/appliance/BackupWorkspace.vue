<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { applianceApi, type BackupItem } from '../../api/appliance/client'
import type { DesktopFiles } from '../workspace/contracts'
import { bytes } from '../../size'
import AppIcon from '../../components/AppIcon.vue'

const props = defineProps<{ desktopFiles?: DesktopFiles }>()
defineEmits<{ close: [] }>()
const path = ref('')
const items = ref<BackupItem[]>([])
const total = computed(() => items.value.reduce((sum, item) => sum + item.size, 0))
const createdAt = (item: BackupItem) => new Date(item.created * 1000).toLocaleString()
const error = ref('')
const notice = ref('')
const restored = ref('')
const busy = ref(false)
const loading = ref(false)
const controller = new AbortController()
// DesktopWindow remounts on a target change. Never read a new target during a write.
const remote = props.desktopFiles?.folder?.remote
watch(() => props.desktopFiles?.folder, folder => {
  path.value = folder && folder.path !== '.' ? folder.path : ''
  notice.value = ''
  restored.value = ''
}, { immediate: true })

async function refresh() {
  loading.value = true
  error.value = ''
  try {
    const result = await applianceApi.backup<BackupItem[]>('backup-list', { path: '.' }, controller.signal, remote?.id)
    items.value = result.sort((a, b) => b.created - a.created)
  } catch (reason) {
    items.value = []
    error.value = reason instanceof Error ? reason.message : '无法读取备份列表'
  } finally { loading.value = false }
}
async function save(item?: BackupItem, remove = false) {
  if (busy.value || loading.value) return
  if (item) {
    const target = remote ? remote.hostname + ' (' + remote.id + ')' : '本机'
    const record = target + '「' + item.path + '」于 ' + createdAt(item) + ' 创建的备份'
    if (!window.confirm(remove
      ? '永久删除' + record + '？只删除这一份备份，原目录和已恢复的副本不受影响。此操作无法撤销。'
      : '恢复' + record + '？已有同名目录时将另存为副本。')) return
  }
  busy.value = true
  notice.value = error.value = restored.value = ''
  try {
    if (item && remove) {
      await applianceApi.backup('backup-delete', { id: item.id }, controller.signal, remote?.id)
      notice.value = '已删除 /' + item.path + ' 的一份备份'
      await refresh()
    } else if (item) {
      const result = await applianceApi.backup<{ path: string }>('backup-restore', { id: item.id }, controller.signal, remote?.id)
      restored.value = result.path.replace(/^\.\//, '')
      notice.value = '已恢复到 /' + restored.value
    } else {
      const result = await applianceApi.backup<BackupItem>('backup-create', { path: path.value }, controller.signal, remote?.id)
      notice.value = '已备份 /' + result.path + ' · ' + bytes(result.size)
      path.value = ''
      await refresh()
    }
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : '备份操作失败，请刷新后核对结果。'
  } finally { busy.value = false }
}
onMounted(refresh)
onBeforeUnmount(() => controller.abort())
defineExpose({ canLeave: () => !busy.value })
</script>

<template>
  <section class="appliance" aria-label="文件备份">
    <header><h2><AppIcon name="backups" :size="22" />文件备份</h2>
      <p>备份保存在{{ remote ? '远程主机「' + remote.hostname + '」' : '本机' }}的文件根目录内。恢复时保留已有同名目录。</p>
    </header>
    <form class="toolbar" @submit.prevent="save()">
      <label>目录路径<input v-model="path" required placeholder="例如 docs" :disabled="busy" /></label>
      <button :disabled="busy || loading || !path.trim()">创建备份</button>
      <button type="button" :disabled="busy || loading" @click="refresh">刷新</button>
    </form>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="notice" class="notice" role="status">{{ notice }}</p>
    <button v-if="desktopFiles && restored" :disabled="!desktopFiles.available" @click="desktopFiles.open(restored)">打开恢复目录</button>
    <p v-if="busy || loading" role="status">{{ busy ? '正在处理备份…' : '正在读取备份…' }}</p>
    <p v-else-if="!error && !items.length" class="empty">还没有备份。</p>
    <p v-if="items.length" class="summary">{{ items.length }} 份备份 · 共 {{ bytes(total) }}</p>
    <ul v-if="items.length">
      <li v-for="item in items" :key="item.id">
        <div><b>{{ item.name }}</b><span>{{ item.path }} · {{ bytes(item.size) }} · {{ createdAt(item) }}</span></div>
        <div class="actions">
          <button :disabled="busy || loading" @click="save(item)">恢复</button>
          <button class="delete" :disabled="busy || loading" @click="save(item, true)">删除备份</button>
        </div>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; }
.toolbar,li,.actions { display:flex; gap:10px; align-items:flex-end; flex-wrap:wrap; } label { display:flex; flex-direction:column; gap:6px; flex:1; min-width:min(240px,100%); font-size:12px; }
input,button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; } button { cursor:pointer; } button:disabled { opacity:.45; }
ul { list-style:none; padding:0; display:grid; gap:10px; } li { justify-content:space-between; border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; } li > div:first-child { display:grid; gap:4px; min-width:0; overflow-wrap:anywhere; }
.delete { color:#fdb8b8; } .summary { font-size:13px; color:#b6cee8; }
.error { color:#fca5a5; } .notice { color:#5eead4; }
</style>
