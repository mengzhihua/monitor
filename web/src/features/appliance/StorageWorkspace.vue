<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
import HistoryStorage from './HistoryStorage.vue'
import { bytes } from './size'
</script>

<template>
  <InventoryPanel title="存储管理" icon="storage" :load="applianceApi.storage"
    description="查看本机监控历史、磁盘、挂载卷、软件 RAID 和 SMART 健康。" v-slot="{ snap }">
    <HistoryStorage v-if="snap.history" :history="snap.history" />
    <p v-if="!snap.smart_available" class="warning" role="status">{{ snap.smart_reason }}</p>
    <h3>磁盘</h3>
    <p v-if="!snap.disks.length" class="empty">当前系统没有列出块设备。</p>
    <ul v-else>
      <li v-for="item in snap.disks" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.model || '未知型号' }} · {{ bytes(item.size) }}<template v-if="item.smart"> · SMART {{ item.smart }}</template><template v-if="item.temperature"> · {{ item.temperature }}°C</template></span>
      </li>
    </ul>
    <h3>存储卷</h3>
    <ul>
      <li v-for="item in snap.volumes" :key="item.mount">
        <b>{{ item.mount }}</b>
        <span>{{ item.device }} · {{ item.fstype }} · 可用 {{ bytes(item.free) }} / {{ bytes(item.total) }}</span>
      </li>
    </ul>
    <h3>软件 RAID</h3>
    <p v-if="!snap.arrays.length" class="empty">没有检测到 mdadm 阵列。</p>
    <ul v-else>
      <li v-for="item in snap.arrays" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.level }} · {{ item.state }} · {{ (item.devices || []).join(', ') }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
