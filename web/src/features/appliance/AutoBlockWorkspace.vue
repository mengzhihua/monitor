<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="自动封锁" icon="autoblock" :load="applianceApi.autoblock"
    description="列出本机 fail2ban 监狱及是否启用。不显示封锁动作，也不改配置。" v-slot="{ snap }">
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="item in snap.jails" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.enabled ? '已启用' : '未启用' }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
