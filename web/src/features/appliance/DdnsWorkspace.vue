<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="DDNS" icon="ddns" :load="applianceApi.ddns"
    description="读取本机 ddclient 或 inadyn 配置中的服务商和主机名。不显示密码，也不改配置。" v-slot="{ snap }">
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="item in snap.clients" :key="item.path">
        <b>{{ item.name }}</b>
        <span>{{ item.provider || '未知服务商' }} · {{ item.hosts.join(', ') || '未配置主机名' }} · {{ item.path }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
