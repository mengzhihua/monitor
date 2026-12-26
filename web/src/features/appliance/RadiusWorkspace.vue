<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="RADIUS" icon="radius" :load="applianceApi.radius"
    description="查看本机 RADIUS 是否监听，并列出客户端。不显示共享密钥，也不改配置。" v-slot="{ snap }">
    <ul>
      <li><b>认证</b><span>{{ !snap.listen_available ? '无法检查 1812 端口监听状态' : (snap.listening_auth ? '1812 端口正在监听' : '1812 端口未监听') }}</span></li>
      <li><b>计费</b><span>{{ !snap.listen_available ? '无法检查 1813 端口监听状态' : (snap.listening_acct ? '1813 端口正在监听' : '1813 端口未监听') }}</span></li>
    </ul>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-if="snap.clients.length">
      <li v-for="item in snap.clients" :key="item.name">
        <b>{{ item.name }}</b>
        <span>{{ item.address || '未配置地址' }}</span>
      </li>
    </ul>
  </InventoryPanel>
</template>
