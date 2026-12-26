<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="打印机" icon="printers" :load="applianceApi.printers"
    description="查看本机 CUPS 是否监听，并列出打印机。不显示设备凭据，也不改配置。" v-slot="{ snap }">
    <p>{{ snap.listening ? '631 端口正在监听' : '631 端口未监听' }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="item in snap.printers" :key="item.name">
        <b>{{ item.name }}{{ item.default ? ' · 默认' : '' }}</b>
        <span>{{ item.info || item.uri || '未配置设备' }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
