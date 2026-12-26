<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="Bonjour" icon="bonjour" :load="applianceApi.bonjour"
    description="列出本机 Avahi 服务文件。不启停守护进程，也不改配置。" v-slot="{ snap }">
    <p>{{ snap.enabled ? '已找到 Avahi 配置' : '未找到 Avahi 配置' }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="item in snap.services" :key="item.file">
        <b>{{ item.name }}</b>
        <span>{{ item.file }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
