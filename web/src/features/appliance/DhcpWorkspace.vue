<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="DHCP" icon="dhcp" :load="applianceApi.dhcp"
    description="读取本机 dhcpd 与 dnsmasq 的地址池和租约。不改配置，也不回收地址。" v-slot="{ snap }">
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <h3 v-if="snap.ranges.length">地址池</h3>
    <ul v-if="snap.ranges.length">
      <li v-for="(item, index) in snap.ranges" :key="index">
        <b>{{ item.start }} – {{ item.end }}</b>
        <span>{{ item.subnet || item.source }}</span>
      </li>
    </ul>
    <h3 v-if="snap.leases.length">租约</h3>
    <ul v-if="snap.leases.length">
      <li v-for="item in snap.leases" :key="item.address + (item.mac || '')">
        <b>{{ item.address }}</b>
        <span>{{ item.hostname || '未知主机' }}<template v-if="item.mac"> · {{ item.mac }}</template></span>
      </li>
    </ul>
  </InventoryPanel>
</template>
