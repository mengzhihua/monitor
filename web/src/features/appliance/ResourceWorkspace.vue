<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
import ResourceProcesses from './ResourceProcesses.vue'
import ResourceOverview from './ResourceOverview.vue'

withDefaults(defineProps<{ visible?: boolean }>(), { visible: true })
</script>

<template>
  <InventoryPanel title="资源监视器" icon="resources" :load="applianceApi.resources"
    description="展开磁盘或网络查看传输速率。点击刷新可重读设备清单、累计量和进程。" v-slot="{ snap, busy, invalidate }">
    <ResourceOverview :visible="visible" :snap="snap" :busy="busy" @denied="invalidate" />
    <ResourceProcesses :snap="snap" />
  </InventoryPanel>
</template>
