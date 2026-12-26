<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="LDAP" icon="ldap" :load="applianceApi.ldap"
    description="查看本机 LDAP 是否监听，以及目录后缀。不显示绑定密码，也不改配置。" v-slot="{ snap }">
    <ul>
      <li><b>LDAP</b><span>{{ snap.listening_ldap ? '389 端口正在监听' : '389 端口未监听' }}</span></li>
      <li><b>LDAPS</b><span>{{ snap.listening_ldaps ? '636 端口正在监听' : '636 端口未监听' }}</span></li>
    </ul>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-if="snap.suffixes.length">
      <li v-for="item in snap.suffixes" :key="item"><b>{{ item }}</b></li>
    </ul>
  </InventoryPanel>
</template>
