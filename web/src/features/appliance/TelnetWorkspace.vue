<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="Telnet" icon="telnet" :load="applianceApi.telnet"
    description="查看本机 Telnet 是否监听。不改配置。" v-slot="{ snap }">
    <p>{{ snap.listening ? snap.port + ' 端口正在监听' : snap.port + ' 端口未监听' }}{{ snap.engine ? ' · ' + snap.engine : '' }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <p v-else>{{ snap.enabled ? '服务已启用' : '服务未启用' }}</p>
  </InventoryPanel>
</template>
