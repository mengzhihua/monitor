<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="媒体服务器" icon="dlna" :load="applianceApi.dlna"
    description="查看本机 DLNA 是否监听，并列出媒体目录。不改写配置。" v-slot="{ snap }">
    <p>{{ snap.listening ? snap.port + ' 端口正在监听' : snap.port + ' 端口未监听' }}{{ snap.name ? ' · ' + snap.name : '' }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="item in snap.media_dirs" :key="item"><b>{{ item }}</b></li>
    </ul>
  </InventoryPanel>
</template>
