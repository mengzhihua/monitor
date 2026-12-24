<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type BackupItem } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const path = ref('')
const items = ref<BackupItem[]>([])
const error = ref('')
const notice = ref('')
const busy = ref(false)

async function refresh() {
  error.value = ''
  try {
    items.value = await applianceApi.backup('backup-list', { path: '.' }) as BackupItem[]
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : '无法读取备份列表'
  }
}
async function create() {
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await applianceApi.backup('backup-create', { path: path.value.trim() })
    notice.value = '已创建备份。'
    path.value = ''
    await refresh()
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : '备份失败'
  } finally {
    busy.value = false
  }
}
async function restore(id: string) {
  busy.value = true
  error.value = ''
  try {
    await applianceApi.backup('backup-restore', { id })
    notice.value = '已恢复备份。'
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : '恢复失败'
  } finally {
    busy.value = false
  }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="文件备份">
    <header><h2><AppIcon name="backups" :size="22" />文件备份</h2><p>在云桌面文件根目录内备份文件夹，并恢复到原位置。</p></header>
    <form class="toolbar" @submit.prevent="create">
      <label>目录路径<input v-model="path" required placeholder="例如 docs" /></label>
      <button :disabled="busy || !path.trim()">创建备份</button>
      <button type="button" :disabled="busy" @click="refresh">刷新</button>
    </form>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="notice" class="notice" role="status">{{ notice }}</p>
    <p v-if="!items.length" class="empty">还没有备份。</p>
    <ul v-else>
      <li v-for="item in items" :key="item.id">
        <div><b>{{ item.name }}</b><span>{{ item.path }} · {{ new Date(item.created * 1000).toLocaleString() }}</span></div>
        <button :disabled="busy" @click="restore(item.id)">恢复</button>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span { color:#94a3b8; font-size:13px; }
.toolbar,li { display:flex; gap:10px; align-items:flex-end; flex-wrap:wrap; } label { display:flex; flex-direction:column; gap:6px; flex:1; min-width:min(240px,100%); font-size:12px; }
input,button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; } button { cursor:pointer; } button:disabled { opacity:.45; }
ul { list-style:none; padding:0; display:grid; gap:10px; } li { justify-content:space-between; border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; } li div { display:grid; gap:4px; }
.error { color:#fca5a5; } .notice { color:#5eead4; }
</style>
