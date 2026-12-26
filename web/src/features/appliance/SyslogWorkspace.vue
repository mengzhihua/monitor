<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="Syslog" icon="syslog" :load="applianceApi.syslog"
    description="查看本机 syslog 是否监听，并列出转发目标。不改配置。" v-slot="{ snap }">
    <ul>
      <li><b>UDP</b><span>{{ snap.listening_udp ? '514 端口正在监听' : '514 端口未监听' }}</span></li>
      <li><b>TCP</b><span>{{ snap.listening_tcp ? '514 端口正在监听' : '514 端口未监听' }}</span></li>
    </ul>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-if="snap.forwards.length">
      <li v-for="item in snap.forwards" :key="item"><b>{{ item }}</b></li>
    </ul>
  </InventoryPanel>
</template>
