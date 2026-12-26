<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="TFTP" icon="tftp" :load="applianceApi.tftp"
    description="查看本机 TFTP 是否监听，以及根目录。不改配置。" v-slot="{ snap }">
    <p>{{ !snap.listen_available ? '无法检查 69 端口监听状态' : (snap.listening ? '69 端口正在监听' : '69 端口未监听') }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <p v-else-if="snap.root">根目录 {{ snap.root }}</p>
  </InventoryPanel>
</template>
