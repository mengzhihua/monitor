<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="iSCSI" icon="iscsi" :load="applianceApi.iscsi"
    description="列出本机 LIO iSCSI 目标及其 LUN。不创建或删除目标。" v-slot="{ snap }">
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="item in snap.targets" :key="item.iqn">
        <b>{{ item.iqn }}</b>
        <span>{{ item.luns.join(', ') || '无 LUN' }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
