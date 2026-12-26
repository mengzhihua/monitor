<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="证书" icon="certificates" :load="applianceApi.certificates"
    description="列出本机 TLS 证书的主体和到期时间。不显示私钥，也不改配置。" v-slot="{ snap }">
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-if="snap.certificates.length">
      <li v-for="item in snap.certificates" :key="item.path">
        <b>{{ item.subject || item.path }}</b>
        <span>{{ item.path }} · 剩余 {{ item.days_left ?? 0 }} 天</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
