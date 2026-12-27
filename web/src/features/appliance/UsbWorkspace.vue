<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
import { bytes } from '../../size'
</script>

<template>
  <InventoryPanel title="USB 设备" icon="usb" :load="applianceApi.usb"
    description="列出本机可移动磁盘及其挂载点。不执行弹出或格式化。" v-slot="{ snap }">
    <p v-if="!snap.devices.length" class="empty">当前没有检测到 USB 或可移动磁盘。</p>
    <ul v-else>
      <li v-for="item in snap.devices" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.model || '未知型号' }} · {{ bytes(item.size) }} · {{ item.mounts.join(', ') || '未挂载' }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
