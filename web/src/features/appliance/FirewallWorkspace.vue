<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="防火墙" icon="firewall" :load="applianceApi.firewall"
    description="列出本机 ufw、firewalld 或 iptables 规则。不添加、不删除规则。" v-slot="{ snap }">
    <p v-if="snap.engine">引擎：{{ snap.engine }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li v-for="(item, index) in snap.rules" :key="index">
        <b>{{ item.source }}</b>
        <span>{{ item.text }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
