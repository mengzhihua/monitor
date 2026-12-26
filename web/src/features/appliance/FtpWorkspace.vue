<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="FTP" icon="ftp" :load="applianceApi.ftp"
    description="查看本机 FTP 是否监听，以及匿名访问和 TLS。不显示密码，也不改配置。" v-slot="{ snap }">
    <p>{{ snap.listening ? snap.port + ' 端口正在监听' : snap.port + ' 端口未监听' }}{{ snap.engine ? ' · ' + snap.engine : '' }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li><b>匿名访问</b><span>{{ snap.anonymous ? '已启用' : '未启用' }}</span></li>
      <li><b>TLS</b><span>{{ snap.tls ? '已启用' : '未启用' }}</span></li>
      <li v-if="snap.root"><b>根目录</b><span>{{ snap.root }}</span></li>
    </ul>
  </InventoryPanel>
</template>
