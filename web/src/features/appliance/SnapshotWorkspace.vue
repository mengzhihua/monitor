<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type SnapshotInventory } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<SnapshotInventory | null>(null)
const error = ref('')
async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.snapshots() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取快照' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="快照">
    <header><h2><AppIcon name="snapshots" :size="22" />快照</h2><p>列出本机 btrfs 与 ZFS 快照。不创建、不删除、不回滚。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap && !snap.available" class="empty">{{ snap.reason }}</p>
    <p v-else-if="snap?.reason" class="empty">{{ snap.reason }}</p>
    <p v-if="snap?.available && !snap.items.length" class="empty">当前没有可显示的快照。</p>
    <ul v-else-if="snap">
      <li v-for="item in snap.items" :key="item.kind + item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.kind }}<template v-if="item.source"> · {{ item.source }}</template><template v-if="item.created"> · {{ item.created }}</template></span>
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
