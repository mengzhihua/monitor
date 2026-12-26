<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="rsync" icon="rsync" :load="applianceApi.rsync"
    description="列出本机 rsync 守护进程模块。不改写配置，也不启动同步。" v-slot="{ snap }">
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="item in snap.modules" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.path || '未配置路径' }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
