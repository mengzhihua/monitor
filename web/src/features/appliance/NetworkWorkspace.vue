<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="网络" icon="network" :load="applianceApi.network"
    description="查看本机网卡、地址、默认网关和 DNS。" v-slot="{ snap }">
    <p>默认网关<br /><b>{{ snap.gateway || '未检测到' }}</b></p>
    <p>DNS<br /><b>{{ snap.dns.join(', ') || '未检测到' }}</b></p>
    <ul>
      <li v-for="item in snap.interfaces" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.addrs.join(', ') || '无地址' }}<template v-if="item.mac"> · {{ item.mac }}</template></span>
      </li>
    </ul>
  </InventoryPanel>
</template>
