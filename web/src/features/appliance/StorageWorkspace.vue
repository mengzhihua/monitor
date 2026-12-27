<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
import HistoryStorage from './HistoryStorage.vue'
import StorageInventory from './StorageInventory.vue'

defineProps<{ desktopEnabled: boolean }>()
defineEmits<{ analyze: []; plugins: [] }>()
</script>

<template>
  <InventoryPanel title="存储管理" icon="storage" :load="applianceApi.storage"
    description="查看本机卷容量、磁盘健康、软件 RAID 和监控历史占用。" v-slot="{ snap }">
    <StorageInventory :snap="snap" :desktop-enabled="desktopEnabled" @analyze="$emit('analyze')" @plugins="$emit('plugins')" />
    <HistoryStorage v-if="snap.history" :history="snap.history" />
  </InventoryPanel>
</template>
