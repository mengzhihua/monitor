<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="DNS 服务" icon="dns" :load="applianceApi.dnsServer"
    description="查看本机 DNS 服务是否监听，以及 BIND 区域。这与「网络」页里的客户端 DNS 不同。不改配置。" v-slot="{ snap }">
    <ul>
      <li><b>监听</b><span>{{ snap.listening ? '53 端口正在监听' : '53 端口未监听' }}</span></li>
      <li><b>引擎</b><span>{{ snap.engine || '未检测到' }}</span></li>
    </ul>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-if="snap.zones.length">
      <li v-for="zone in snap.zones" :key="zone"><b>{{ zone }}</b></li>
    </ul>
  </InventoryPanel>
</template>
