<script setup lang="ts">
import { applianceApi } from '../../api/appliance/client'
import InventoryPanel from './InventoryPanel.vue'
import type { DesktopFiles } from '../workspace/contracts'

defineProps<{ desktopFiles?: DesktopFiles }>()
</script>

<template>
  <InventoryPanel title="共享与安全" icon="shares" :load="applianceApi.shares"
    description="查看文件根目录、SMB/NFS 共享、本机账号和 HTTPS 证书。" v-slot="{ snap }">
    <p>文件根目录<br /><b>{{ snap.file_root || '未配置' }}</b></p>
    <h3>文件服务</h3>
    <ul>
      <li v-for="item in snap.services" :key="item.name">
        <b>{{ item.name.toUpperCase() }}</b>
        <span>端口 {{ item.port }} · {{ item.listening ? '正在监听' : '未监听' }}</span>
      </li>
    </ul>
    <h3>SMB 共享</h3>
    <p v-if="!snap.smb_shares.length" class="empty">没有读到 smb.conf 中的共享。</p>
    <ul v-else>
      <li v-for="item in snap.smb_shares" :key="item.name">
        <b>{{ item.name }}</b><span>{{ item.path || '未写 path' }}</span>
        <button v-if="desktopFiles && item.file_path" :disabled="!desktopFiles.available"
          @click="desktopFiles.open(item.file_path)">在文件管理中打开</button>
      </li>
    </ul>
    <h3>NFS 导出</h3>
    <p v-if="!snap.nfs_exports.length" class="empty">没有读到 /etc/exports。</p>
    <ul v-else>
      <li v-for="item in snap.nfs_exports" :key="item.path">
        <b>{{ item.path }}</b><span>{{ item.clients }}</span>
        <button v-if="desktopFiles && item.file_path" :disabled="!desktopFiles.available"
          @click="desktopFiles.open(item.file_path)">在文件管理中打开</button>
      </li>
    </ul>
    <h3>本机账号</h3>
    <p v-if="!snap.users.length" class="empty">当前使用共享令牌或外部登录，没有本地用户列表。</p>
    <ul v-else>
      <li v-for="item in snap.users" :key="item.name"><b>{{ item.name }}</b><span>{{ item.role }}</span></li>
    </ul>
    <h3>HTTPS 证书</h3>
    <p v-if="!snap.certificate.configured" class="empty">当前监听未配置 TLS 证书。</p>
    <p v-else-if="snap.certificate.error" class="warning">{{ snap.certificate.error }}</p>
    <p v-else>{{ snap.certificate.subject }} · 剩余 {{ snap.certificate.days_left }} 天</p>
  </InventoryPanel>
</template>

<style scoped>
button { margin-top:8px; border:1px solid #475569; border-radius:7px; background:#111e30; color:#99f6e4; padding:8px 11px; font:inherit; cursor:pointer; }
button:disabled { opacity:.5; }
</style>
