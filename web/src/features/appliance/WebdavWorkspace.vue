<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="WebDAV" icon="webdav" :load="applianceApi.webdav"
    description="查看本机 WebDAV 是否监听，以及共享目录。不显示凭据，也不改配置。" v-slot="{ snap }">
    <ul>
      <li><b>HTTP</b><span>{{ snap.listening_http ? snap.http_port + ' 端口正在监听' : snap.http_port + ' 端口未监听' }}</span></li>
      <li><b>HTTPS</b><span>{{ snap.listening_https ? snap.https_port + ' 端口正在监听' : snap.https_port + ' 端口未监听' }}</span></li>
    </ul>
    <p v-if="snap.engine">引擎 {{ snap.engine }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-if="snap.roots.length">
      <li v-for="item in snap.roots" :key="item"><b>目录</b><span>{{ item }}</span></li>
    </ul>
  </InventoryPanel>
</template>
