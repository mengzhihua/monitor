<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="NTP 服务" icon="ntp" :load="applianceApi.ntpServer"
    description="查看本机 NTP 是否监听，以及上游服务器。这与信息中心的客户端同步状态不同。不改配置。" v-slot="{ snap }">
    <p>{{ snap.listening ? '123 端口正在监听' : '123 端口未监听' }}{{ snap.engine ? ' · ' + snap.engine : '' }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="item in snap.servers" :key="'s-' + item"><b>{{ item }}</b><span>上游服务器</span></li>
      <li v-for="item in snap.allow" :key="'a-' + item"><b>{{ item }}</b><span>允许访问</span></li>
    </ul>
  </InventoryPanel>
</template>
