<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
</script>

<template>
  <InventoryPanel title="SSH" icon="ssh" :load="applianceApi.ssh"
    description="查看本机 SSH 与 SFTP 设置。不显示主机密钥，也不改配置。" v-slot="{ snap }">
    <p>{{ snap.listening ? snap.port + ' 端口正在监听' : snap.port + ' 端口未监听' }}</p>
    <p v-if="snap.reason" class="empty">{{ snap.reason }}</p>
    <ul v-else>
      <li><b>密码登录</b><span>{{ snap.password_auth ? '已启用' : '未启用' }}</span></li>
      <li><b>公钥登录</b><span>{{ snap.pubkey_auth ? '已启用' : '未启用' }}</span></li>
      <li><b>root 登录</b><span>{{ snap.permit_root_login || '未配置' }}</span></li>
      <li><b>SFTP</b><span>{{ snap.sftp ? '已启用' : '未启用' }}</span></li>
    </ul>
  </InventoryPanel>
</template>
