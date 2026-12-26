<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="配额" icon="quota" :load="applianceApi.quotas"
    description="读取本机用户磁盘配额。不修改限额。" v-slot="{ snap }">
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="item in snap.entries" :key="item.mount + item.user">
        <b>{{ item.user }}</b>
        <span>{{ item.mount || '未知设备' }} · 已用 {{ item.used || '-' }} · 软限 {{ item.soft || '-' }} · 硬限 {{ item.hard || '-' }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
