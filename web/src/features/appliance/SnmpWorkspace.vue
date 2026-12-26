<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="SNMP" icon="snmp" :load="applianceApi.snmp"
    description="查看本机 SNMP 是否监听，以及位置和联系人。不显示团体名，也不改配置。" v-slot="{ snap }">
    <ul>
      <li><b>监听</b><span>{{ snap.listening ? '161 端口正在监听' : '161 端口未监听' }}</span></li>
      <li><b>位置</b><span>{{ snap.location || '未配置' }}</span></li>
      <li><b>联系人</b><span>{{ snap.contact || '未配置' }}</span></li>
    </ul>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
  </InventoryPanel>
</template>
