<script setup lang="ts">
import { computed, ref } from 'vue'
import { applianceApi, type ResourceSnapshot } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
import { bytes } from './size'
import ResourceOverview from './ResourceOverview.vue'

const search = ref('')
const query = computed(() => search.value.trim().toLowerCase())
function matches(item: ResourceSnapshot['processes'][number]) {
  return (item.name || '未知进程').toLowerCase().includes(query.value) || String(item.pid).includes(query.value)
}
</script>

<template>
  <InventoryPanel title="资源监视器" icon="resources" :load="applianceApi.resources"
    description="查看本机用量与硬件读数。点击刷新可重新读取磁盘、网络和进程。" v-slot="{ snap, busy, invalidate }">
    <ResourceOverview :snap="snap" :busy="busy" @denied="invalidate" />
    <p class="empty">本机快照<template v-if="snap.captured_at"> · {{ new Date(snap.captured_at * 1000).toLocaleTimeString('zh-CN', { hour12: false }) }}</template> · 磁盘与网络显示累计量</p>
    <details v-if="snap.disks.length">
      <summary><h3>磁盘</h3> · {{ snap.disks.length }}</summary>
      <ul>
        <li v-for="item in snap.disks" :key="item.name">
          <b>{{ item.name }}</b>
          <span>读取 {{ bytes(item.read) }} · 写入 {{ bytes(item.write) }}</span>
        </li>
      </ul>
    </details>
    <details v-if="snap.networks.length">
      <summary><h3>网络</h3> · {{ snap.networks.length }}</summary>
      <ul>
        <li v-for="item in snap.networks" :key="item.name">
          <b>{{ item.name }}</b>
          <span>接收 {{ bytes(item.recv) }} · 发送 {{ bytes(item.sent) }}</span>
        </li>
      </ul>
    </details>
    <div class="processes">
      <h3>进程</h3>
      <input v-if="snap.processes.length" v-model="search" type="search" placeholder="筛选名称或 PID" aria-label="筛选进程名称或 PID">
    </div>
    <p v-if="snap.processes.length" class="empty">按进程启动以来的平均 CPU 占用排序，最多显示 20 个进程。</p>
    <p v-else class="empty">暂无可用进程信息</p>
    <p v-if="snap.processes.length && !snap.processes.some(matches)" class="empty" role="status">当前快照中没有匹配的进程</p>
    <ul v-else>
      <li v-for="item in snap.processes.filter(matches)" :key="item.pid">
        <b>{{ item.name || '未知进程' }} · PID {{ item.pid }}</b>
        <span>CPU {{ item.cpu.toFixed(1) }}% · 内存 {{ bytes(item.memory) }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>

<style scoped>
summary { cursor:pointer; padding:11px 2px; border-bottom:1px solid #334155; }
summary h3 { display:inline; }
summary::marker { color:#5eead4; }
.processes { margin-top:16px; display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:8px; }
.processes h3 { margin:0; }
input { background:#0f172a; color:#e2e8f0; border:1px solid #475569; padding:8px 10px; font:inherit; border-radius:7px; max-width:100%; min-width:0; }
li { display:flex; flex-wrap:wrap; gap:4px 16px; justify-content:space-between; align-items:baseline; }
</style>
