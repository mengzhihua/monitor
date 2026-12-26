<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="杀毒" icon="antivirus" :load="applianceApi.antivirus"
    description="查看本机 ClamAV 是否可用，以及病毒库时间。不显示扫描结果，也不改配置。" v-slot="{ snap }">
    <p>{{ snap.listening ? '杀毒服务可用' : '杀毒服务未监听' }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-if="snap.socket"><b>套接字</b><span>{{ snap.socket }}</span></li>
      <li v-if="snap.port"><b>端口</b><span>{{ snap.port }}</span></li>
      <li v-if="snap.database_dir"><b>病毒库</b><span>{{ snap.database_dir }}</span></li>
      <li v-if="snap.signature_time"><b>更新时间</b><span>{{ new Date(snap.signature_time * 1000).toLocaleString() }}</span></li>
    </ul>
  </InventoryPanel>
</template>
