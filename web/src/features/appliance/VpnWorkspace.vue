<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="VPN" icon="vpn" :load="applianceApi.vpn"
    description="列出本机 WireGuard 与 OpenVPN 配置名称。不显示密钥，也不启停隧道。" v-slot="{ snap }">
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="item in snap.tunnels" :key="item.source">
        <b>{{ item.name }}</b>
        <span>{{ item.kind }} · {{ item.source }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
