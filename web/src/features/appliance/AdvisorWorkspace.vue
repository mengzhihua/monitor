<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="安全顾问" icon="shield" :load="applianceApi.advisor"
    description="只读查看本机监听端口、SSH 和防火墙状态。" v-slot="{ snap }">
    <ul>
      <li v-for="item in snap.checks" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.status }}<template v-if="item.detail"> · {{ item.detail }}</template></span>
      </li>
    </ul>
    <h3>监听端口</h3>
    <p v-if="!snap.listeners.length" class="empty">没有读到监听端口。</p>
    <ul v-else>
      <li v-for="item in snap.listeners" :key="item.address + ':' + item.port">
        <b>{{ item.port }}</b>
        <span>{{ item.address }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
